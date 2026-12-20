package channel

import (
	"context"
	"errors"
	"strings"
	"time"

	busevent "github.com/amjil/mgl-event-bus/pkg/event"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt/internal/messagingclient"
)

var (
	ErrForbidden    = errors.New("forbidden")
	ErrNotFound     = errors.New("not found")
	ErrInvalidInput = errors.New("invalid input")
)

type Channel struct {
	ChannelID               uuid.UUID `json:"channel_id"`
	ServerID                uuid.UUID `json:"server_id"`
	MessagingConversationID uuid.UUID `json:"messaging_conversation_id"`
	Name                    string    `json:"name"`
	Topic                   string    `json:"topic"`
	Position                int       `json:"position"`
	CreatedAt               time.Time `json:"created_at"`
}

type Integration struct {
	IntegrationID uuid.UUID `json:"integration_id"`
	ChannelID     uuid.UUID `json:"channel_id"`
	EventSubject  string    `json:"event_subject"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
}

type SubjectAccessPolicy interface {
	IsAdminOnlySubject(subject string) bool
}

type Service struct {
	db            *pgxpool.Pool
	msgCli        messagingclient.Client
	subjectPolicy SubjectAccessPolicy
}

func NewService(db *pgxpool.Pool, msgCli messagingclient.Client, subjectPolicy SubjectAccessPolicy) *Service {
	return &Service{db: db, msgCli: msgCli, subjectPolicy: subjectPolicy}
}

func (s *Service) isAdminOnlySubject(subject string) bool {
	return s.subjectPolicy != nil && s.subjectPolicy.IsAdminOnlySubject(subject)
}

func (s *Service) ListByServer(ctx context.Context, actorID, serverID uuid.UUID) ([]Channel, error) {
	if _, err := s.memberRole(ctx, actorID, serverID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `
		SELECT channel_id, server_id, messaging_conversation_id, name, topic, position, created_at
		FROM channels
		WHERE server_id = $1 AND archived_at IS NULL
		ORDER BY position ASC, created_at ASC
	`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Channel, 0)
	for rows.Next() {
		var c Channel
		if err := rows.Scan(&c.ChannelID, &c.ServerID, &c.MessagingConversationID, &c.Name, &c.Topic, &c.Position, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) Create(ctx context.Context, actorID, serverID uuid.UUID, name, topic string) (*Channel, error) {
	role, err := s.memberRole(ctx, actorID, serverID)
	if err != nil {
		return nil, err
	}
	if role != "owner" && role != "admin" {
		return nil, ErrForbidden
	}

	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return nil, ErrInvalidInput
	}

	// Collect current server members so the new channel is immediately accessible to everyone in the server.
	rows, err := s.db.Query(ctx, `SELECT user_id FROM server_members WHERE server_id = $1`, serverID)
	if err != nil {
		return nil, err
	}
	var memberIDs []uuid.UUID
	for rows.Next() {
		var uid uuid.UUID
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return nil, err
		}
		memberIDs = append(memberIDs, uid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	convID, err := s.msgCli.CreateChannel(ctx, actorID, name, memberIDs)
	if err != nil {
		return nil, err
	}

	ch := &Channel{
		ChannelID:               uuid.New(),
		ServerID:                serverID,
		MessagingConversationID: convID,
		Name:                    name,
		Topic:                   strings.TrimSpace(topic),
	}

	err = s.db.QueryRow(ctx, `
		INSERT INTO channels (channel_id, server_id, messaging_conversation_id, name, topic, position, created_by)
		VALUES (
			$1, $2, $3, $4, $5,
			COALESCE((SELECT MAX(position) + 1 FROM channels WHERE server_id = $2 AND archived_at IS NULL), 0),
			$6
		)
		RETURNING position, created_at
	`, ch.ChannelID, ch.ServerID, ch.MessagingConversationID, ch.Name, ch.Topic, actorID).Scan(&ch.Position, &ch.CreatedAt)
	if err != nil {
		return nil, err
	}
	return ch, nil
}

func (s *Service) Archive(ctx context.Context, actorID, channelID uuid.UUID) error {
	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return err
	}
	role, err := s.memberRole(ctx, actorID, serverID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "admin" {
		return ErrForbidden
	}

	_, err = s.db.Exec(ctx, `UPDATE channels SET archived_at = NOW() WHERE channel_id = $1 AND archived_at IS NULL`, channelID)
	return err
}

func (s *Service) Update(ctx context.Context, actorID, channelID uuid.UUID, name, topic string) (*Channel, error) {
	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	role, err := s.memberRole(ctx, actorID, serverID)
	if err != nil {
		return nil, err
	}
	if role != "owner" && role != "admin" {
		return nil, ErrForbidden
	}

	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return nil, ErrInvalidInput
	}

	var ch Channel
	err = s.db.QueryRow(ctx, `
		UPDATE channels
		SET name = $2, topic = $3
		WHERE channel_id = $1 AND archived_at IS NULL
		RETURNING channel_id, server_id, messaging_conversation_id, name, topic, position, created_at
	`, channelID, name, strings.TrimSpace(topic)).Scan(
		&ch.ChannelID, &ch.ServerID, &ch.MessagingConversationID, &ch.Name, &ch.Topic, &ch.Position, &ch.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &ch, nil
}

// BindEventSubject binds any valid mgl-event-bus concrete subject to receive notices in channelID.
func (s *Service) BindEventSubject(ctx context.Context, actorID uuid.UUID, isSystemAdmin bool, channelID uuid.UUID, eventSubject string) (*Integration, error) {
	eventSubject = strings.TrimSpace(eventSubject)
	if err := busevent.ValidateSubject(eventSubject); err != nil {
		return nil, ErrInvalidInput
	}

	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	role, err := s.memberRole(ctx, actorID, serverID)
	if err != nil {
		return nil, err
	}
	if role != "owner" && role != "admin" {
		return nil, ErrForbidden
	}
	if s.isAdminOnlySubject(eventSubject) && !isSystemAdmin {
		return nil, ErrForbidden
	}

	integ := &Integration{
		IntegrationID: uuid.New(),
		ChannelID:     channelID,
		EventSubject:  eventSubject,
		Enabled:       true,
	}
	err = s.db.QueryRow(ctx, `
		INSERT INTO channel_integrations (integration_id, channel_id, event_subject, enabled, created_by)
		VALUES ($1, $2, $3, TRUE, $4)
		ON CONFLICT (channel_id, event_subject)
		DO UPDATE SET enabled = TRUE
		RETURNING integration_id, created_at
	`, integ.IntegrationID, integ.ChannelID, integ.EventSubject, actorID).Scan(&integ.IntegrationID, &integ.CreatedAt)
	if err != nil {
		return nil, err
	}
	return integ, nil
}

func (s *Service) UnbindEventSubject(ctx context.Context, actorID uuid.UUID, isSystemAdmin bool, channelID, integrationID uuid.UUID) error {
	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return err
	}
	role, err := s.memberRole(ctx, actorID, serverID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "admin" {
		return ErrForbidden
	}

	var eventSubject string
	err = s.db.QueryRow(ctx, `
		SELECT event_subject
		FROM channel_integrations
		WHERE integration_id = $1 AND channel_id = $2
	`, integrationID, channelID).Scan(&eventSubject)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if s.isAdminOnlySubject(eventSubject) && !isSystemAdmin {
		return ErrForbidden
	}

	_, err = s.db.Exec(ctx, `DELETE FROM channel_integrations WHERE integration_id = $1 AND channel_id = $2`, integrationID, channelID)
	return err
}

func (s *Service) ListIntegrations(ctx context.Context, actorID uuid.UUID, isSystemAdmin bool, channelID uuid.UUID) ([]Integration, error) {
	serverID, err := s.serverIDOfChannel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if _, err := s.memberRole(ctx, actorID, serverID); err != nil {
		return nil, err
	}

	rows, err := s.db.Query(ctx, `
		SELECT integration_id, channel_id, event_subject, enabled, created_at
		FROM channel_integrations
		WHERE channel_id = $1
		ORDER BY created_at ASC
	`, channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Integration, 0)
	for rows.Next() {
		var i Integration
		if err := rows.Scan(&i.IntegrationID, &i.ChannelID, &i.EventSubject, &i.Enabled, &i.CreatedAt); err != nil {
			return nil, err
		}
		if !isSystemAdmin && s.isAdminOnlySubject(i.EventSubject) {
			continue
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *Service) memberRole(ctx context.Context, userID, serverID uuid.UUID) (string, error) {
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
	return role, err
}

func (s *Service) serverIDOfChannel(ctx context.Context, channelID uuid.UUID) (uuid.UUID, error) {
	var serverID uuid.UUID
	err := s.db.QueryRow(ctx, `SELECT server_id FROM channels WHERE channel_id = $1 AND archived_at IS NULL`, channelID).Scan(&serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	return serverID, err
}
