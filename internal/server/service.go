package server

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt/internal/messagingclient"
)

var (
	ErrForbidden     = errors.New("forbidden")
	ErrNotFound      = errors.New("not found")
	ErrInvalidInput  = errors.New("invalid input")
	ErrInviteExpired = errors.New("invite expired or exhausted")
)

type Server struct {
	ServerID    uuid.UUID  `json:"server_id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	IconImageID *uuid.UUID `json:"icon_image_id,omitempty"`
	OwnerID     uuid.UUID  `json:"owner_id"`
	MyRole      string     `json:"my_role,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type Member struct {
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Nickname    string    `json:"nickname"`
	AvatarURL   string    `json:"avatar_url"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joined_at"`
}

type Invite struct {
	Code      string     `json:"code"`
	ServerID  uuid.UUID  `json:"server_id"`
	MaxUses   int        `json:"max_uses"`
	Uses      int        `json:"uses"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type Service struct {
	db              *pgxpool.Pool
	msgCli          messagingclient.Client
	logger          *slog.Logger
	onMemberRemoved func(userID uuid.UUID)
}

func NewService(db *pgxpool.Pool, msgCli messagingclient.Client, logger *slog.Logger) *Service {
	return &Service{db: db, msgCli: msgCli, logger: logger}
}

func (s *Service) SetOnMemberRemoved(fn func(userID uuid.UUID)) {
	s.onMemberRemoved = fn
}

// Create creates a new server along with one default text channel backed by mgl-messaging.
func (s *Service) Create(ctx context.Context, ownerID uuid.UUID, name, description string, iconImageID *uuid.UUID) (*Server, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return nil, ErrInvalidInput
	}

	const defaultChannelName = "ᠶᠡᠷᠦᠩᠬᠡᠢ" // "general" in Traditional Mongolian

	// Create backing mgl-messaging channel before opening the DB transaction.
	convID, err := s.msgCli.CreateChannel(ctx, ownerID, defaultChannelName, nil)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	srv := &Server{
		ServerID:    uuid.New(),
		Name:        name,
		Description: strings.TrimSpace(description),
		IconImageID: iconImageID,
		OwnerID:     ownerID,
		MyRole:      "owner",
	}

	if err := tx.QueryRow(ctx, `
		INSERT INTO servers (server_id, name, description, icon_image_id, owner_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING created_at
	`, srv.ServerID, srv.Name, srv.Description, srv.IconImageID, srv.OwnerID).Scan(&srv.CreatedAt); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO server_members (server_id, user_id, role)
		VALUES ($1, $2, 'owner')
	`, srv.ServerID, ownerID); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO channels (channel_id, server_id, messaging_conversation_id, name, position, created_by)
		VALUES ($1, $2, $3, $4, 0, $5)
	`, uuid.New(), srv.ServerID, convID, defaultChannelName, ownerID); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return srv, nil
}

func (s *Service) ListMine(ctx context.Context, userID uuid.UUID) ([]Server, error) {
	rows, err := s.db.Query(ctx, `
		SELECT s.server_id, s.name, s.description, s.icon_image_id, s.owner_id, m.role, s.created_at
		FROM servers s
		JOIN server_members m ON m.server_id = s.server_id
		WHERE m.user_id = $1 AND s.archived_at IS NULL
		ORDER BY s.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Server, 0)
	for rows.Next() {
		var item Server
		if err := rows.Scan(&item.ServerID, &item.Name, &item.Description, &item.IconImageID, &item.OwnerID, &item.MyRole, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) ListMembers(ctx context.Context, actorID, serverID uuid.UUID) ([]Member, error) {
	if _, err := s.requireRole(ctx, actorID, serverID, "member"); err != nil {
		return nil, err
	}

	rows, err := s.db.Query(ctx, `
		SELECT u.user_id, u.username, u.display_name, m.nickname, u.avatar_url, m.role, m.joined_at
		FROM server_members m
		JOIN users u ON u.user_id = m.user_id
		WHERE m.server_id = $1
		ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, m.joined_at ASC
	`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Member, 0)
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.Nickname, &m.AvatarURL, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpdateMyNickname updates the caller's per-server display nickname.
// An empty string clears the nickname and falls back to the user's global display_name.
func (s *Service) UpdateMyNickname(ctx context.Context, userID, serverID uuid.UUID, nickname string) (string, error) {
	if _, err := s.requireRole(ctx, userID, serverID, "member"); err != nil {
		return "", err
	}

	nickname = strings.TrimSpace(nickname)
	if len([]rune(nickname)) > 64 {
		return "", ErrInvalidInput
	}

	tag, err := s.db.Exec(ctx, `
		UPDATE server_members
		SET nickname = $3
		WHERE server_id = $1 AND user_id = $2
	`, serverID, userID, nickname)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrForbidden
	}
	return nickname, nil
}

func (s *Service) CreateInvite(ctx context.Context, actorID, serverID uuid.UUID, maxUses int, ttl time.Duration) (*Invite, error) {
	if _, err := s.requireRole(ctx, actorID, serverID, "admin"); err != nil {
		return nil, err
	}

	code := randomInviteCode()
	var exp *time.Time
	if ttl > 0 {
		t := time.Now().UTC().Add(ttl)
		exp = &t
	}
	if maxUses < 0 {
		maxUses = 0
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO server_invites (code, server_id, created_by, max_uses, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, code, serverID, actorID, maxUses, exp)
	if err != nil {
		return nil, err
	}

	return &Invite{Code: code, ServerID: serverID, MaxUses: maxUses, ExpiresAt: exp}, nil
}

// JoinByInvite adds userID to the server and syncs membership across all active server channels in mgl-messaging.
func (s *Service) JoinByInvite(ctx context.Context, userID uuid.UUID, code string) (uuid.UUID, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return uuid.Nil, ErrInvalidInput
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)

	var (
		serverID  uuid.UUID
		createdBy uuid.UUID
		maxUses   int
		uses      int
		expiresAt *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT i.server_id, i.created_by, i.max_uses, i.uses, i.expires_at
		FROM server_invites i
		JOIN servers s ON s.server_id = i.server_id
		WHERE i.code = $1 AND s.archived_at IS NULL
		FOR UPDATE OF i
	`, code).Scan(&serverID, &createdBy, &maxUses, &uses, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}

	if (expiresAt != nil && time.Now().UTC().After(*expiresAt)) || (maxUses > 0 && uses >= maxUses) {
		return uuid.Nil, ErrInviteExpired
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO server_members (server_id, user_id, role)
		VALUES ($1, $2, 'member')
		ON CONFLICT (server_id, user_id) DO NOTHING
	`, serverID, userID)
	if err != nil {
		return uuid.Nil, err
	}

	if tag.RowsAffected() > 0 {
		if _, err := tx.Exec(ctx, `UPDATE server_invites SET uses = uses + 1 WHERE code = $1`, code); err != nil {
			return uuid.Nil, err
		}
	}

	convIDs, err := s.listServerConvIDsTx(ctx, tx, serverID)
	if err != nil {
		return uuid.Nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}

	// Best-effort sync into every channel conversation outside the DB transaction;
	// ListByServer / ListMyChannels will self-heal any transient RPC failure.
	for _, convID := range convIDs {
		if err := s.msgCli.AddMembers(ctx, convID, createdBy, []uuid.UUID{userID}); err != nil {
			s.logger.Warn("failed to sync joined member to messaging channel",
				"server_id", serverID, "conversation_id", convID, "user_id", userID, "error", err)
		}
	}
	return serverID, nil
}

func (s *Service) RemoveMember(ctx context.Context, actorID, serverID, targetUserID uuid.UUID) error {
	actorRole, err := s.requireRole(ctx, actorID, serverID, "member")
	if err != nil {
		return err
	}

	isSelf := actorID == targetUserID
	if isSelf && actorRole == "owner" {
		return ErrForbidden
	}
	if !isSelf && actorRole != "owner" && actorRole != "admin" {
		return ErrForbidden
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var targetRole string
	err = tx.QueryRow(ctx, `SELECT role FROM server_members WHERE server_id = $1 AND user_id = $2`, serverID, targetUserID).Scan(&targetRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !isSelf && (targetRole == "owner" || (actorRole == "admin" && targetRole == "admin")) {
		return ErrForbidden
	}

	if _, err := tx.Exec(ctx, `DELETE FROM server_members WHERE server_id = $1 AND user_id = $2`, serverID, targetUserID); err != nil {
		return err
	}

	convIDs, err := s.listServerConvIDsTx(ctx, tx, serverID)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if s.onMemberRemoved != nil {
		s.onMemberRemoved(targetUserID)
	}

	reason := "removed"
	if isSelf {
		reason = "left"
	}
	for _, convID := range convIDs {
		if err := s.msgCli.RemoveMember(ctx, convID, targetUserID, actorID, reason); err != nil {
			s.logger.Warn("failed to remove member from messaging channel",
				"server_id", serverID, "conversation_id", convID, "user_id", targetUserID, "error", err)
		}
	}
	return nil
}

func (s *Service) Update(ctx context.Context, actorID, serverID uuid.UUID, name, description string) (*Server, error) {
	role, err := s.requireRole(ctx, actorID, serverID, "admin")
	if err != nil {
		return nil, err
	}

	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return nil, ErrInvalidInput
	}

	var srv Server
	err = s.db.QueryRow(ctx, `
		UPDATE servers
		SET name = $2, description = $3
		WHERE server_id = $1 AND archived_at IS NULL
		RETURNING server_id, name, description, icon_image_id, owner_id, created_at
	`, serverID, name, strings.TrimSpace(description)).Scan(
		&srv.ServerID, &srv.Name, &srv.Description, &srv.IconImageID, &srv.OwnerID, &srv.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	srv.MyRole = role
	return &srv, nil
}

func (s *Service) Archive(ctx context.Context, actorID, serverID uuid.UUID) error {
	if _, err := s.requireRole(ctx, actorID, serverID, "owner"); err != nil {
		return err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE servers SET archived_at = NOW()
		WHERE server_id = $1 AND archived_at IS NULL
	`, serverID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `
		UPDATE channels SET archived_at = NOW()
		WHERE server_id = $1 AND archived_at IS NULL
	`, serverID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) UpdateMemberRole(ctx context.Context, actorID, serverID, targetUserID uuid.UUID, newRole string) error {
	if _, err := s.requireRole(ctx, actorID, serverID, "owner"); err != nil {
		return err
	}
	if actorID == targetUserID {
		return ErrForbidden
	}
	if newRole != "admin" && newRole != "member" {
		return ErrInvalidInput
	}

	tag, err := s.db.Exec(ctx, `
		UPDATE server_members
		SET role = $3
		WHERE server_id = $1 AND user_id = $2 AND role <> 'owner'
	`, serverID, targetUserID, newRole)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) requireRole(ctx context.Context, userID, serverID uuid.UUID, minRole string) (string, error) {
	var role string
	err := s.db.QueryRow(ctx, `
		SELECT m.role
		FROM server_members m
		JOIN servers s ON s.server_id = m.server_id
		WHERE m.server_id = $1 AND m.user_id = $2 AND s.archived_at IS NULL
	`, serverID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrForbidden
	}
	if err != nil {
		return "", err
	}
	if minRole == "admin" && role != "owner" && role != "admin" {
		return "", ErrForbidden
	}
	if minRole == "owner" && role != "owner" {
		return "", ErrForbidden
	}
	return role, nil
}

func (s *Service) listServerConvIDsTx(ctx context.Context, tx pgx.Tx, serverID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT messaging_conversation_id FROM channels
		WHERE server_id = $1 AND archived_at IS NULL
	`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func randomInviteCode() string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
}
