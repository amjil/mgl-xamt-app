package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt-server/internal/domain"
	"xamt-server/internal/ws"
)

var nonSlugRe = regexp.MustCompile(`[^a-z0-9-]+`)

type ServerHandler struct {
	pool *pgxpool.Pool
	hub  *ws.Hub
}

func NewServerHandler(pool *pgxpool.Pool, hub *ws.Hub) *ServerHandler {
	return &ServerHandler{pool: pool, hub: hub}
}

type memberDTO struct {
	ServerID    string          `json:"server_id"`
	UserID      string          `json:"user_id"`
	Role        string          `json:"role"`
	Nickname    *string         `json:"nickname"`
	Permissions int32           `json:"permissions"`
	JoinedAt    time.Time       `json:"joined_at"`
	User        *domain.UserDTO `json:"user"`
}

type inviteDTO struct {
	ID         string     `json:"id"`
	Code       string     `json:"code"`
	Uses       int32      `json:"uses"`
	MaxUses    *int32     `json:"max_uses"`
	ExpiresAt  *time.Time `json:"expires_at"`
	InsertedAt time.Time  `json:"inserted_at"`
}

// GET /api/v1/servers/discover?q=&limit=20
func (h *ServerHandler) Discover(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := ParseIntParam(r.URL.Query().Get("limit"), 20, 1, 50)

	pattern := "%" + q + "%"
	rows, err := h.pool.Query(r.Context(), `
		SELECT s.id, s.name, s.slug, s.description, s.icon, s.visibility,
		       s.owner_id, s.inserted_at
		FROM servers s
		WHERE s.visibility = 'public'
		  AND NOT EXISTS (
		      SELECT 1 FROM server_members sm
		      WHERE sm.server_id = s.id AND sm.user_id = $1
		  )
		  AND ($2 = '' OR s.name ILIKE $3 OR s.slug ILIKE $3 OR COALESCE(s.description, '') ILIKE $3)
		ORDER BY s.inserted_at DESC
		LIMIT $4
	`, sess.User.ID, q, pattern, limit)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	out := make([]domain.ServerDTO, 0)
	for rows.Next() {
		var s domain.ServerDTO
		if err := rows.Scan(
			&s.ID, &s.Name, &s.Slug, &s.Description, &s.Icon,
			&s.Visibility, &s.OwnerID, &s.InsertedAt,
		); err != nil {
			WriteError(w, http.StatusInternalServerError, "scan_error", nil)
			return
		}
		out = append(out, s)
	}
	WriteOK(w, http.StatusOK, out)
}

// POST /api/v1/servers
func (h *ServerHandler) CreateServer(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	if sess.User.GlobalRole != "creator" && sess.User.GlobalRole != "admin" {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var body struct {
		Name        string  `json:"name"`
		Slug        string  `json:"slug"`
		Description *string `json:"description"`
		Visibility  string  `json:"visibility"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	name := strings.TrimSpace(body.Name)
	if name == "" || len([]rune(name)) > 80 {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"name": {"is invalid"}})
		return
	}

	visibility := body.Visibility
	if visibility != "public" && visibility != "private" {
		visibility = "private"
	}

	baseSlug := normalizeSlug(body.Slug)
	if baseSlug == "" {
		baseSlug = normalizeSlug(name)
	}
	if baseSlug == "" {
		baseSlug = "server-" + uuid.NewString()[:8]
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	slug, err := pickUniqueServerSlug(r.Context(), tx, baseSlug)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	serverID := uuid.NewString()
	channelID := uuid.NewString()
	now := time.Now().UTC()

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO servers (id, name, slug, description, visibility, owner_id, inserted_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
	`, serverID, name, slug, body.Description, visibility, sess.User.ID, now); err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"slug": {"already taken"}})
		return
	}

	ownerPerms := domain.OwnerPermissions
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO server_members (id, server_id, user_id, role, permissions, joined_at, inserted_at, updated_at)
		VALUES ($1, $2, $3, 'owner', $4, $5, $5, $5)
	`, uuid.NewString(), serverID, sess.User.ID, ownerPerms, now); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO channels (id, server_id, name, slug, type, position, inserted_at, updated_at)
		VALUES ($1, $2, 'general', 'general', 'text', 0, $3, $3)
	`, channelID, serverID, now); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	WriteOK(w, http.StatusCreated, domain.ServerDTO{
		ID:                serverID,
		Name:              name,
		Slug:              slug,
		Description:       body.Description,
		Visibility:        visibility,
		OwnerID:           sess.User.ID,
		ViewerPermissions: &ownerPerms,
		InsertedAt:        now,
		Channels: []domain.ChannelDTO{
			{ID: channelID, ServerID: serverID, Name: "general", Slug: "general", Type: "text", Position: 0},
		},
	})
}

// PATCH /api/v1/servers/{server_id}
func (h *ServerHandler) UpdateServer(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok := ParseUUID(r.PathValue("server_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_server_id", nil)
		return
	}

	if !h.hasServerPerm(r.Context(), serverID, sess.User.ID, domain.PermManageServer) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var cur domain.ServerDTO
	err := h.pool.QueryRow(r.Context(), `
		SELECT id, name, slug, description, icon, visibility, owner_id, inserted_at
		FROM servers WHERE id = $1
	`, serverID).Scan(
		&cur.ID, &cur.Name, &cur.Slug, &cur.Description, &cur.Icon,
		&cur.Visibility, &cur.OwnerID, &cur.InsertedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "server_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	var body struct {
		Name        *string `json:"name"`
		Slug        *string `json:"slug"`
		Description *string `json:"description"`
		Visibility  *string `json:"visibility"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	if body.Name != nil {
		if n := strings.TrimSpace(*body.Name); n != "" {
			cur.Name = n
		}
	}
	if body.Slug != nil {
		if sl := normalizeSlug(*body.Slug); sl != "" {
			cur.Slug = sl
		}
	}
	if body.Description != nil {
		cur.Description = body.Description
	}
	if body.Visibility != nil && (*body.Visibility == "public" || *body.Visibility == "private") {
		cur.Visibility = *body.Visibility
	}

	_, err = h.pool.Exec(r.Context(), `
		UPDATE servers
		SET name = $2, slug = $3, description = $4, visibility = $5, updated_at = NOW()
		WHERE id = $1
	`, serverID, cur.Name, cur.Slug, cur.Description, cur.Visibility)
	if err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"slug": {"invalid or already taken"}})
		return
	}

	WriteOK(w, http.StatusOK, cur)
}

// POST /api/v1/servers/{server_id}/join
func (h *ServerHandler) JoinServer(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok := ParseUUID(r.PathValue("server_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_server_id", nil)
		return
	}

	var srv domain.ServerDTO
	err := h.pool.QueryRow(r.Context(), `
		SELECT id, name, slug, description, icon, visibility, owner_id, inserted_at
		FROM servers WHERE id = $1
	`, serverID).Scan(
		&srv.ID, &srv.Name, &srv.Slug, &srv.Description, &srv.Icon,
		&srv.Visibility, &srv.OwnerID, &srv.InsertedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "server_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if srv.Visibility != "public" {
		WriteError(w, http.StatusForbidden, "invite_only", nil)
		return
	}

	now := time.Now().UTC()
	tag, err := h.pool.Exec(r.Context(), `
		INSERT INTO server_members (id, server_id, user_id, role, permissions, joined_at, inserted_at, updated_at)
		VALUES ($1, $2, $3, 'member', $4, $5, $5, $5)
		ON CONFLICT (server_id, user_id) DO NOTHING
	`, uuid.NewString(), serverID, sess.User.ID, domain.DefaultMemberPermissions, now)
	if err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "join_failed", nil)
		return
	}

	if tag.RowsAffected() > 0 {
		u := sess.User
		h.hub.BroadcastEvent("server:"+serverID, "member.joined", memberDTO{
			ServerID:    serverID,
			UserID:      sess.User.ID,
			Role:        "member",
			Permissions: domain.DefaultMemberPermissions,
			JoinedAt:    now,
			User:        &u,
		})
	}

	WriteOK(w, http.StatusOK, srv)
}

// GET /api/v1/servers/{server_id}/members?q=&limit=50&offset=0
func (h *ServerHandler) ListMembers(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok := ParseUUID(r.PathValue("server_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_server_id", nil)
		return
	}

	if !h.isMember(r.Context(), serverID, sess.User.ID) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	q := r.URL.Query().Get("q")
	hasQuery := r.URL.Query().Has("q")

	var rows pgx.Rows
	var err error
	if hasQuery {
		limit := ParseIntParam(r.URL.Query().Get("limit"), 8, 1, 50)
		pattern := "%" + strings.TrimSpace(q) + "%"
		rows, err = h.pool.Query(r.Context(), `
			SELECT sm.server_id, sm.user_id, sm.role, sm.nickname, sm.permissions, sm.joined_at,
			       u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
			       u.status_emoji, u.status_text, u.global_role, u.is_bot
			FROM server_members sm
			JOIN users u ON u.id = sm.user_id
			WHERE sm.server_id = $1
			  AND ($2 = '' OR u.username ILIKE $3 OR COALESCE(u.display_name, '') ILIKE $3)
			ORDER BY u.username ASC
			LIMIT $4
		`, serverID, strings.TrimSpace(q), pattern, limit)
	} else {
		limit := ParseIntParam(r.URL.Query().Get("limit"), 50, 1, 100)
		offset := ParseIntParam(r.URL.Query().Get("offset"), 0, 0, 10000)
		rows, err = h.pool.Query(r.Context(), `
			SELECT sm.server_id, sm.user_id, sm.role, sm.nickname, sm.permissions, sm.joined_at,
			       u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
			       u.status_emoji, u.status_text, u.global_role, u.is_bot
			FROM server_members sm
			JOIN users u ON u.id = sm.user_id
			WHERE sm.server_id = $1
			ORDER BY CASE sm.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, sm.joined_at ASC
			LIMIT $2 OFFSET $3
		`, serverID, limit, offset)
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	out := make([]memberDTO, 0)
	for rows.Next() {
		var m memberDTO
		var u domain.UserDTO
		if err := rows.Scan(
			&m.ServerID, &m.UserID, &m.Role, &m.Nickname, &m.Permissions, &m.JoinedAt,
			&u.ID, &u.Username, &u.DisplayName, &u.Avatar,
			&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot,
		); err != nil {
			WriteError(w, http.StatusInternalServerError, "scan_error", nil)
			return
		}
		u.DisplayName = u.EffectiveDisplayName()
		m.User = &u
		out = append(out, m)
	}
	WriteOK(w, http.StatusOK, out)
}

// PATCH /api/v1/servers/{server_id}/members/{user_id}/role
func (h *ServerHandler) ChangeMemberRole(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok1 := ParseUUID(r.PathValue("server_id"))
	targetID, ok2 := ParseUUID(r.PathValue("user_id"))
	if !ok1 || !ok2 {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return
	}

	var body struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024)).Decode(&body); err != nil ||
		(body.Role != "admin" && body.Role != "member") {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_role", nil)
		return
	}

	if !h.hasServerPerm(r.Context(), serverID, sess.User.ID, domain.PermManageServer) || targetID == sess.User.ID {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var curRole string
	err := h.pool.QueryRow(
		r.Context(),
		`SELECT role FROM server_members WHERE server_id = $1 AND user_id = $2`,
		serverID, targetID,
	).Scan(&curRole)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "member_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if curRole == "owner" {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	nextPerms := domain.DefaultMemberPermissions
	if body.Role == "admin" {
		nextPerms = domain.DefaultAdminPermissions
	}

	var m memberDTO
	var u domain.UserDTO
	err = h.pool.QueryRow(r.Context(), `
		UPDATE server_members sm
		SET role = $3, permissions = $4, updated_at = NOW()
		FROM users u
		WHERE sm.server_id = $1 AND sm.user_id = $2 AND u.id = sm.user_id
		RETURNING sm.server_id, sm.user_id, sm.role, sm.nickname, sm.permissions, sm.joined_at,
		          u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
		          u.status_emoji, u.status_text, u.global_role, u.is_bot
	`, serverID, targetID, body.Role, nextPerms).Scan(
		&m.ServerID, &m.UserID, &m.Role, &m.Nickname, &m.Permissions, &m.JoinedAt,
		&u.ID, &u.Username, &u.DisplayName, &u.Avatar,
		&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot,
	)
	if err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "role_update_failed", nil)
		return
	}
	u.DisplayName = u.EffectiveDisplayName()
	m.User = &u

	h.hub.BroadcastEvent("server:"+serverID, "member.updated", m)

	// If demoted so view_channel is lost, kick live sockets (defensive; presets always keep view)
	if !domain.HasPermission(nextPerms, domain.PermViewChannel) {
		h.hub.EvictUserFromServer(serverID, targetID)
	}

	WriteOK(w, http.StatusOK, m)
}

// DELETE /api/v1/servers/{server_id}/members/{user_id}
func (h *ServerHandler) KickMember(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok1 := ParseUUID(r.PathValue("server_id"))
	targetID, ok2 := ParseUUID(r.PathValue("user_id"))
	if !ok1 || !ok2 {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return
	}

	if targetID == sess.User.ID {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var actorRole string
	var actorPerms int32
	err := h.pool.QueryRow(
		r.Context(),
		`SELECT role, permissions FROM server_members WHERE server_id = $1 AND user_id = $2`,
		serverID, sess.User.ID,
	).Scan(&actorRole, &actorPerms)
	if err != nil || !domain.HasPermission(actorPerms, domain.PermKickMembers) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var targetRole string
	err = h.pool.QueryRow(
		r.Context(),
		`SELECT role FROM server_members WHERE server_id = $1 AND user_id = $2`,
		serverID, targetID,
	).Scan(&targetRole)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "member_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	// Owner cannot be kicked; admins can only be kicked by owner
	if targetRole == "owner" || (targetRole == "admin" && actorRole != "owner") {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	if _, err := h.pool.Exec(
		r.Context(),
		`DELETE FROM server_members WHERE server_id = $1 AND user_id = $2`,
		serverID, targetID,
	); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	// Broadcast before eviction so the kicked client receives member.removed and redirects
	h.hub.BroadcastEvent("server:"+serverID, "member.removed", map[string]string{
		"server_id": serverID,
		"user_id":   targetID,
	})
	h.hub.EvictUserFromServer(serverID, targetID)

	WriteOK(w, http.StatusOK, map[string]bool{"kicked": true})
}

// POST /api/v1/servers/{server_id}/channels
func (h *ServerHandler) CreateChannel(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok := ParseUUID(r.PathValue("server_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_server_id", nil)
		return
	}
	if !h.hasServerPerm(r.Context(), serverID, sess.User.ID, domain.PermManageChannels) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var body struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	name := strings.TrimSpace(body.Name)
	if name == "" || len([]rune(name)) > 64 {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"name": {"is invalid"}})
		return
	}
	chType := body.Type
	if chType != "text" && chType != "announcement" {
		chType = "text"
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	var maxPos int32
	_ = tx.QueryRow(r.Context(), `SELECT COALESCE(MAX(position), -1) FROM channels WHERE server_id = $1`, serverID).Scan(&maxPos)

	baseSlug := normalizeSlug(name)
	if baseSlug == "" {
		baseSlug = "ch-" + uuid.NewString()[:6]
	}
	slug, err := pickUniqueChannelSlug(r.Context(), tx, serverID, baseSlug)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	ch := domain.ChannelDTO{
		ID:       uuid.NewString(),
		ServerID: serverID,
		Name:     name,
		Slug:     slug,
		Type:     chType,
		Position: maxPos + 1,
	}
	now := time.Now().UTC()

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO channels (id, server_id, name, slug, type, position, inserted_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
	`, ch.ID, ch.ServerID, ch.Name, ch.Slug, ch.Type, ch.Position, now); err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", nil)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	h.hub.BroadcastEvent("server:"+serverID, "channels.changed", map[string]string{"server_id": serverID})
	WriteOK(w, http.StatusCreated, ch)
}

// PATCH /api/v1/channels/{channel_id}
func (h *ServerHandler) UpdateChannel(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	channelID, ok := ParseUUID(r.PathValue("channel_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_channel_id", nil)
		return
	}

	var ch domain.ChannelDTO
	err := h.pool.QueryRow(r.Context(), `
		SELECT id, server_id, name, slug, type, position FROM channels WHERE id = $1
	`, channelID).Scan(&ch.ID, &ch.ServerID, &ch.Name, &ch.Slug, &ch.Type, &ch.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "channel_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if !h.hasServerPerm(r.Context(), ch.ServerID, sess.User.ID, domain.PermManageChannels) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var body struct {
		Name *string `json:"name"`
		Type *string `json:"type"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}
	if body.Name != nil {
		n := strings.TrimSpace(*body.Name)
		if n == "" || len([]rune(n)) > 64 {
			WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"name": {"is invalid"}})
			return
		}
		ch.Name = n
	}
	if body.Type != nil && (*body.Type == "text" || *body.Type == "announcement") {
		ch.Type = *body.Type
	}

	if _, err := h.pool.Exec(r.Context(), `
		UPDATE channels SET name = $2, type = $3, updated_at = NOW() WHERE id = $1
	`, channelID, ch.Name, ch.Type); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	h.hub.BroadcastEvent("server:"+ch.ServerID, "channels.changed", map[string]string{"server_id": ch.ServerID})
	WriteOK(w, http.StatusOK, ch)
}

// DELETE /api/v1/channels/{channel_id}
func (h *ServerHandler) DeleteChannel(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	channelID, ok := ParseUUID(r.PathValue("channel_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_channel_id", nil)
		return
	}

	var serverID string
	err := h.pool.QueryRow(r.Context(), `SELECT server_id FROM channels WHERE id = $1`, channelID).Scan(&serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "channel_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if !h.hasServerPerm(r.Context(), serverID, sess.User.ID, domain.PermManageChannels) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var count int
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM channels WHERE server_id = $1`, serverID).Scan(&count)
	if count <= 1 {
		WriteError(w, http.StatusUnprocessableEntity, "last_channel", nil)
		return
	}

	if _, err := h.pool.Exec(r.Context(), `DELETE FROM channels WHERE id = $1`, channelID); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	h.hub.BroadcastEvent("server:"+serverID, "channels.changed", map[string]string{"server_id": serverID})
	WriteOK(w, http.StatusOK, map[string]bool{"deleted": true})
}

// POST /api/v1/channels/{channel_id}/move
func (h *ServerHandler) MoveChannel(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	channelID, ok := ParseUUID(r.PathValue("channel_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_channel_id", nil)
		return
	}

	var body struct {
		Direction string `json:"direction"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024)).Decode(&body); err != nil ||
		(body.Direction != "up" && body.Direction != "down") {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_direction", nil)
		return
	}

	var serverID string
	err := h.pool.QueryRow(r.Context(), `SELECT server_id FROM channels WHERE id = $1`, channelID).Scan(&serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "channel_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if !h.hasServerPerm(r.Context(), serverID, sess.User.ID, domain.PermManageChannels) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	rows, err := tx.Query(r.Context(), `
		SELECT id, server_id, name, slug, type, position
		FROM channels WHERE server_id = $1
		ORDER BY position ASC, inserted_at ASC
		FOR UPDATE
	`, serverID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	var ordered []domain.ChannelDTO
	targetIdx := -1
	for rows.Next() {
		var ch domain.ChannelDTO
		if rows.Scan(&ch.ID, &ch.ServerID, &ch.Name, &ch.Slug, &ch.Type, &ch.Position) == nil {
			if ch.ID == channelID {
				targetIdx = len(ordered)
			}
			ordered = append(ordered, ch)
		}
	}
	rows.Close()

	swapIdx := targetIdx - 1
	if body.Direction == "down" {
		swapIdx = targetIdx + 1
	}

	if targetIdx >= 0 && swapIdx >= 0 && swapIdx < len(ordered) {
		ordered[targetIdx], ordered[swapIdx] = ordered[swapIdx], ordered[targetIdx]
		for idx := range ordered {
			ordered[idx].Position = int32(idx)
			_, _ = tx.Exec(r.Context(), `UPDATE channels SET position = $2, updated_at = NOW() WHERE id = $1`, ordered[idx].ID, idx)
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	h.hub.BroadcastEvent("server:"+serverID, "channels.changed", map[string]string{"server_id": serverID})
	WriteOK(w, http.StatusOK, ordered)
}

// GET /api/v1/servers/{server_id}/invites
func (h *ServerHandler) ListInvites(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok := ParseUUID(r.PathValue("server_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_server_id", nil)
		return
	}
	if !h.hasServerPerm(r.Context(), serverID, sess.User.ID, domain.PermManageServer) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id, code, uses, max_uses, expires_at, inserted_at
		FROM server_invites WHERE server_id = $1
		ORDER BY inserted_at DESC
	`, serverID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	out := make([]inviteDTO, 0)
	for rows.Next() {
		var inv inviteDTO
		if rows.Scan(&inv.ID, &inv.Code, &inv.Uses, &inv.MaxUses, &inv.ExpiresAt, &inv.InsertedAt) == nil {
			out = append(out, inv)
		}
	}
	WriteOK(w, http.StatusOK, out)
}

// POST /api/v1/servers/{server_id}/invites
func (h *ServerHandler) CreateInvite(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok := ParseUUID(r.PathValue("server_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_server_id", nil)
		return
	}
	if !h.hasServerPerm(r.Context(), serverID, sess.User.ID, domain.PermManageServer) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var body struct {
		MaxUses   *int32     `json:"max_uses"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024)).Decode(&body)

	code := randomInviteCode()
	inv := inviteDTO{
		ID:         uuid.NewString(),
		Code:       code,
		Uses:       0,
		MaxUses:    body.MaxUses,
		ExpiresAt:  body.ExpiresAt,
		InsertedAt: time.Now().UTC(),
	}

	if _, err := h.pool.Exec(r.Context(), `
		INSERT INTO server_invites (id, server_id, created_by_id, code, uses, max_uses, expires_at, inserted_at, updated_at)
		VALUES ($1, $2, $3, $4, 0, $5, $6, $7, $7)
	`, inv.ID, serverID, sess.User.ID, inv.Code, inv.MaxUses, inv.ExpiresAt, inv.InsertedAt); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	WriteOK(w, http.StatusCreated, inv)
}

// DELETE /api/v1/servers/{server_id}/invites/{invite_id}
func (h *ServerHandler) DeleteInvite(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok1 := ParseUUID(r.PathValue("server_id"))
	inviteID, ok2 := ParseUUID(r.PathValue("invite_id"))
	if !ok1 || !ok2 {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return
	}
	if !h.hasServerPerm(r.Context(), serverID, sess.User.ID, domain.PermManageServer) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	tag, err := h.pool.Exec(r.Context(), `DELETE FROM server_invites WHERE id = $1 AND server_id = $2`, inviteID, serverID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if tag.RowsAffected() == 0 {
		WriteError(w, http.StatusNotFound, "invite_not_found", nil)
		return
	}
	WriteOK(w, http.StatusOK, map[string]bool{"deleted": true})
}

// GET /api/v1/invites/{code}
func (h *ServerHandler) ShowInvite(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.PathValue("code"))
	var uses int32
	var maxUses *int32
	var expiresAt *time.Time
	var srv domain.ServerDTO

	err := h.pool.QueryRow(r.Context(), `
		SELECT i.uses, i.max_uses, i.expires_at,
		       s.id, s.name, s.slug, s.description, s.icon, s.visibility, s.owner_id, s.inserted_at
		FROM server_invites i
		JOIN servers s ON s.id = i.server_id
		WHERE i.code = $1
	`, code).Scan(
		&uses, &maxUses, &expiresAt,
		&srv.ID, &srv.Name, &srv.Slug, &srv.Description, &srv.Icon,
		&srv.Visibility, &srv.OwnerID, &srv.InsertedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "invite_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	usable := inviteUsable(uses, maxUses, expiresAt)
	WriteOK(w, http.StatusOK, map[string]any{
		"code":   code,
		"usable": usable,
		"server": srv,
	})
}

// POST /api/v1/invites/{code}/redeem
func (h *ServerHandler) RedeemInvite(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	code := strings.TrimSpace(r.PathValue("code"))

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	var inviteID string
	var uses int32
	var maxUses *int32
	var expiresAt *time.Time
	var srv domain.ServerDTO

	err = tx.QueryRow(r.Context(), `
		SELECT i.id, i.uses, i.max_uses, i.expires_at,
		       s.id, s.name, s.slug, s.description, s.icon, s.visibility, s.owner_id, s.inserted_at
		FROM server_invites i
		JOIN servers s ON s.id = i.server_id
		WHERE i.code = $1
		FOR UPDATE OF i
	`, code).Scan(
		&inviteID, &uses, &maxUses, &expiresAt,
		&srv.ID, &srv.Name, &srv.Slug, &srv.Description, &srv.Icon,
		&srv.Visibility, &srv.OwnerID, &srv.InsertedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "invite_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if !inviteUsable(uses, maxUses, expiresAt) {
		WriteError(w, http.StatusGone, "invite_invalid_or_expired", nil)
		return
	}

	now := time.Now().UTC()
	tag, err := tx.Exec(r.Context(), `
		INSERT INTO server_members (id, server_id, user_id, role, permissions, joined_at, inserted_at, updated_at)
		VALUES ($1, $2, $3, 'member', $4, $5, $5, $5)
		ON CONFLICT (server_id, user_id) DO NOTHING
	`, uuid.NewString(), srv.ID, sess.User.ID, domain.DefaultMemberPermissions, now)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	if tag.RowsAffected() > 0 {
		_, _ = tx.Exec(r.Context(), `UPDATE server_invites SET uses = uses + 1, updated_at = NOW() WHERE id = $1`, inviteID)
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	if tag.RowsAffected() > 0 {
		u := sess.User
		h.hub.BroadcastEvent("server:"+srv.ID, "member.joined", memberDTO{
			ServerID:    srv.ID,
			UserID:      sess.User.ID,
			Role:        "member",
			Permissions: domain.DefaultMemberPermissions,
			JoinedAt:    now,
			User:        &u,
		})
	}

	WriteOK(w, http.StatusOK, srv)
}

func (h *ServerHandler) isMember(ctx context.Context, serverID, userID string) bool {
	var ok bool
	_ = h.pool.QueryRow(
		ctx,
		`SELECT EXISTS(SELECT 1 FROM server_members WHERE server_id = $1 AND user_id = $2)`,
		serverID, userID,
	).Scan(&ok)
	return ok
}

func (h *ServerHandler) hasServerPerm(ctx context.Context, serverID, userID string, perm int32) bool {
	var mask int32
	if err := h.pool.QueryRow(
		ctx,
		`SELECT permissions FROM server_members WHERE server_id = $1 AND user_id = $2`,
		serverID, userID,
	).Scan(&mask); err != nil {
		return false
	}
	return domain.HasPermission(mask, perm)
}

func inviteUsable(uses int32, maxUses *int32, expiresAt *time.Time) bool {
	if expiresAt != nil && time.Now().UTC().After(*expiresAt) {
		return false
	}
	if maxUses != nil && uses >= *maxUses {
		return false
	}
	return true
}

func normalizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "-")
	s = nonSlugRe.ReplaceAllString(s, "")
	s = strings.Trim(s, "-")
	if len(s) > 48 {
		s = s[:48]
	}
	return s
}

func pickUniqueServerSlug(ctx context.Context, tx pgx.Tx, base string) (string, error) {
	cand := base
	for i := 0; i < 6; i++ {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM servers WHERE slug = $1)`, cand).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return cand, nil
		}
		cand = base + "-" + uuid.NewString()[:4]
	}
	return base + "-" + uuid.NewString()[:8], nil
}

func pickUniqueChannelSlug(ctx context.Context, tx pgx.Tx, serverID, base string) (string, error) {
	cand := base
	for i := 0; i < 6; i++ {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM channels WHERE server_id = $1 AND slug = $2)`, serverID, cand).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return cand, nil
		}
		cand = base + "-" + uuid.NewString()[:4]
	}
	return base + "-" + uuid.NewString()[:8], nil
}

func randomInviteCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
