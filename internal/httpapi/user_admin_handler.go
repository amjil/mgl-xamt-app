package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt-server/internal/domain"
)

type UserAdminHandler struct {
	pool *pgxpool.Pool
}

func NewUserAdminHandler(pool *pgxpool.Pool) *UserAdminHandler {
	return &UserAdminHandler{pool: pool}
}

// GET /api/v1/users/{username}
func (h *UserAdminHandler) ShowProfile(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	username := strings.TrimSpace(r.PathValue("username"))

	var u domain.UserDTO
	var bio *string
	var insertedAt time.Time
	err := h.pool.QueryRow(r.Context(), `
		SELECT id, username, COALESCE(display_name, ''), avatar, bio,
		       status_emoji, status_text, global_role, is_bot, inserted_at
		FROM users WHERE username = $1 LIMIT 1
	`, username).Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.Avatar, &bio,
		&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot, &insertedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "user_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	u.DisplayName = u.EffectiveDisplayName()

	type simpleServer struct {
		ID   string  `json:"id"`
		Name string  `json:"name"`
		Slug string  `json:"slug"`
		Icon *string `json:"icon"`
	}
	mutualServers := make([]simpleServer, 0)
	sRows, err := h.pool.Query(r.Context(), `
		SELECT s.id, s.name, s.slug, s.icon
		FROM servers s
		JOIN server_members m1 ON m1.server_id = s.id AND m1.user_id = $1
		JOIN server_members m2 ON m2.server_id = s.id AND m2.user_id = $2
		ORDER BY s.name ASC
	`, sess.User.ID, u.ID)
	if err == nil {
		defer sRows.Close()
		for sRows.Next() {
			var s simpleServer
			if sRows.Scan(&s.ID, &s.Name, &s.Slug, &s.Icon) == nil {
				mutualServers = append(mutualServers, s)
			}
		}
	}

	type recentMsg struct {
		ID         string    `json:"id"`
		PlainText  string    `json:"plain_text"`
		InsertedAt time.Time `json:"inserted_at"`
		Channel    struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Slug string `json:"slug"`
		} `json:"channel"`
		Server struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Slug string `json:"slug"`
		} `json:"server"`
	}
	recent := make([]recentMsg, 0)
	mRows, err := h.pool.Query(r.Context(), `
		SELECT m.id, COALESCE(m.content_html, ''), m.inserted_at,
		       c.id, c.name, c.slug, s.id, s.name, s.slug
		FROM messages m
		JOIN channels c ON c.id = m.channel_id
		JOIN servers s ON s.id = c.server_id
		JOIN server_members sm ON sm.server_id = s.id AND sm.user_id = $2
		WHERE m.user_id = $1
		  AND m.deleted_at IS NULL
		  AND (sm.permissions & $3) = $3
		ORDER BY m.inserted_at DESC
		LIMIT 10
	`, u.ID, sess.User.ID, domain.PermViewChannel)
	if err == nil {
		defer mRows.Close()
		for mRows.Next() {
			var rm recentMsg
			var rawHTML string
			if mRows.Scan(
				&rm.ID, &rawHTML, &rm.InsertedAt,
				&rm.Channel.ID, &rm.Channel.Name, &rm.Channel.Slug,
				&rm.Server.ID, &rm.Server.Name, &rm.Server.Slug,
			) == nil {
				rm.PlainText = stripHTML(rawHTML)
				recent = append(recent, rm)
			}
		}
	}

	WriteOK(w, http.StatusOK, map[string]any{
		"user":            u,
		"bio":             bio,
		"inserted_at":     insertedAt,
		"mutual_servers":  mutualServers,
		"recent_messages": recent,
	})
}

// GET /api/v1/admin/users?q=&limit=100
func (h *UserAdminHandler) AdminListUsers(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	if sess.User.GlobalRole != "admin" {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := ParseIntParam(r.URL.Query().Get("limit"), 100, 1, 200)
	pattern := "%" + q + "%"

	rows, err := h.pool.Query(r.Context(), `
		SELECT id, username, COALESCE(display_name, ''), avatar,
		       status_emoji, status_text, global_role, is_bot
		FROM users
		WHERE $1 = '' OR username ILIKE $2 OR COALESCE(display_name, '') ILIKE $2
		ORDER BY inserted_at DESC
		LIMIT $3
	`, q, pattern, limit)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	users := make([]domain.UserDTO, 0)
	for rows.Next() {
		var u domain.UserDTO
		if rows.Scan(
			&u.ID, &u.Username, &u.DisplayName, &u.Avatar,
			&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot,
		) == nil {
			u.DisplayName = u.EffectiveDisplayName()
			users = append(users, u)
		}
	}

	WriteOK(w, http.StatusOK, users)
}

// GET /api/v1/admin/users/{id}
func (h *UserAdminHandler) AdminShowUser(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	if sess.User.GlobalRole != "admin" {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	targetID, ok := ParseUUID(r.PathValue("id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_user_id", nil)
		return
	}

	var u domain.UserDTO
	var bio *string
	err := h.pool.QueryRow(r.Context(), `
		SELECT id, username, COALESCE(display_name, ''), avatar, bio,
		       status_emoji, status_text, global_role, is_bot
		FROM users WHERE id = $1
	`, targetID).Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.Avatar, &bio,
		&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "user_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	u.DisplayName = u.EffectiveDisplayName()

	type srvItem struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	servers := make([]srvItem, 0)
	rows, err := h.pool.Query(r.Context(), `
		SELECT s.id, s.name, s.slug
		FROM servers s
		JOIN server_members sm ON sm.server_id = s.id AND sm.user_id = $1
		ORDER BY s.name ASC
	`, targetID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var s srvItem
			if rows.Scan(&s.ID, &s.Name, &s.Slug) == nil {
				servers = append(servers, s)
			}
		}
	}

	WriteOK(w, http.StatusOK, map[string]any{
		"user":    u,
		"bio":     bio,
		"servers": servers,
	})
}

// PATCH /api/v1/admin/users/{id}
func (h *UserAdminHandler) AdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	if sess.User.GlobalRole != "admin" {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	targetID, ok := ParseUUID(r.PathValue("id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_user_id", nil)
		return
	}

	var cur domain.UserDTO
	var curBio *string
	err := h.pool.QueryRow(r.Context(), `
		SELECT id, username, COALESCE(display_name, ''), avatar, bio,
		       status_emoji, status_text, global_role, is_bot
		FROM users WHERE id = $1
	`, targetID).Scan(
		&cur.ID, &cur.Username, &cur.DisplayName, &cur.Avatar, &curBio,
		&cur.StatusEmoji, &cur.StatusText, &cur.GlobalRole, &cur.IsBot,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "user_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	var body struct {
		Username    *string `json:"username"`
		DisplayName *string `json:"display_name"`
		Bio         *string `json:"bio"`
		GlobalRole  *string `json:"global_role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	if body.Username != nil {
		if un := strings.TrimSpace(*body.Username); un != "" {
			cur.Username = un
		}
	}
	if body.DisplayName != nil {
		cur.DisplayName = strings.TrimSpace(*body.DisplayName)
	}
	if body.Bio != nil {
		curBio = body.Bio
	}
	if body.GlobalRole != nil {
		nextRole := *body.GlobalRole
		if nextRole != "user" && nextRole != "creator" && nextRole != "admin" {
			WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"global_role": {"is invalid"}})
			return
		}
		// Prevent demoting the last remaining site admin
		if cur.GlobalRole == "admin" && nextRole != "admin" {
			var adminCount int
			_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM users WHERE global_role = 'admin'`).Scan(&adminCount)
			if adminCount <= 1 {
				WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"global_role": {"cannot demote the last admin"}})
				return
			}
		}
		cur.GlobalRole = nextRole
	}

	_, err = h.pool.Exec(r.Context(), `
		UPDATE users
		SET username = $2, display_name = $3, bio = $4, global_role = $5, updated_at = NOW()
		WHERE id = $1
	`, targetID, cur.Username, cur.DisplayName, curBio, cur.GlobalRole)
	if err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"username": {"already taken or invalid"}})
		return
	}

	cur.DisplayName = cur.EffectiveDisplayName()
	WriteOK(w, http.StatusOK, map[string]any{
		"user": cur,
		"bio":  curBio,
	})
}
