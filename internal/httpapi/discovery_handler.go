package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/microcosm-cc/bluemonday"

	"xamt-server/internal/domain"
)

type DiscoveryHandler struct {
	pool      *pgxpool.Pool
	sanitizer *bluemonday.Policy
}

func NewDiscoveryHandler(pool *pgxpool.Pool) *DiscoveryHandler {
	p := bluemonday.UGCPolicy()
	p.AllowAttrs("class", "data-mention-id", "data-mention-username", "contenteditable").OnElements("span")
	p.AllowAttrs("class", "data-block-type").OnElements("div", "p")
	return &DiscoveryHandler{pool: pool, sanitizer: p}
}

type locatedMessageDTO struct {
	domain.MessageDTO
	Channel struct {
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

// GET /api/v1/search/messages?q=&server_id=&limit=30
func (h *DiscoveryHandler) SearchMessages(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		WriteOK(w, http.StatusOK, []locatedMessageDTO{})
		return
	}

	limit := ParseIntParam(r.URL.Query().Get("limit"), 30, 1, 50)
	var serverID *string
	if rawSID := strings.TrimSpace(r.URL.Query().Get("server_id")); rawSID != "" {
		sid, ok := ParseUUID(rawSID)
		if !ok {
			WriteOK(w, http.StatusOK, []locatedMessageDTO{})
			return
		}
		serverID = &sid
	}

	// Multi-token AND ILIKE so Mongolian text with NNBSP / spaces still matches search_text
	tokens := strings.Fields(strings.ToLower(q))
	if len(tokens) == 0 {
		WriteOK(w, http.StatusOK, []locatedMessageDTO{})
		return
	}

	args := []any{sess.User.ID, domain.PermViewChannel, serverID}
	conds := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		args = append(args, "%"+tok+"%")
		conds = append(conds, "COALESCE(m.search_text, '') ILIKE $"+strconv.Itoa(len(args)))
	}
	args = append(args, limit)
	limitIdx := len(args)

	sql := `
		SELECT m.id, m.channel_id, m.user_id, m.content_type, COALESCE(m.content_html, ''),
		       COALESCE(m.content, '{}'::jsonb), m.link_preview, m.reply_to_id,
		       m.is_pinned, m.deleted_at, m.inserted_at, m.updated_at,
		       u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
		       u.status_emoji, u.status_text, u.global_role, u.is_bot,
		       c.id, c.name, c.slug, s.id, s.name, s.slug
		FROM messages m
		JOIN users u ON u.id = m.user_id
		JOIN channels c ON c.id = m.channel_id
		JOIN servers s ON s.id = c.server_id
		JOIN server_members sm ON sm.server_id = s.id AND sm.user_id = $1
		WHERE m.deleted_at IS NULL
		  AND (sm.permissions & $2) = $2
		  AND ($3::uuid IS NULL OR s.id = $3::uuid)
		  AND ` + strings.Join(conds, " AND ") + `
		ORDER BY m.inserted_at DESC
		LIMIT $` + strconv.Itoa(limitIdx)

	rows, err := h.pool.Query(r.Context(), sql, args...)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	out := make([]locatedMessageDTO, 0)
	for rows.Next() {
		var item locatedMessageDTO
		var u domain.UserDTO
		if err := rows.Scan(
			&item.ID, &item.ChannelID, &item.UserID, &item.ContentType, &item.ContentHTML,
			&item.Content, &item.LinkPreview, &item.ReplyToID,
			&item.IsPinned, &item.DeletedAt, &item.InsertedAt, &item.UpdatedAt,
			&u.ID, &u.Username, &u.DisplayName, &u.Avatar,
			&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot,
			&item.Channel.ID, &item.Channel.Name, &item.Channel.Slug,
			&item.Server.ID, &item.Server.Name, &item.Server.Slug,
		); err != nil {
			continue
		}
		u.DisplayName = u.EffectiveDisplayName()
		item.Author = &u
		item.MentionedUserIDs = []string{}
		item.ContentHTML = h.sanitizer.Sanitize(item.ContentHTML)
		item.PlainText = stripHTML(item.ContentHTML)
		out = append(out, item)
	}

	WriteOK(w, http.StatusOK, out)
}

// GET /api/v1/bookmarks?limit=50
func (h *DiscoveryHandler) Bookmarks(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	limit := ParseIntParam(r.URL.Query().Get("limit"), 50, 1, 100)

	rows, err := h.pool.Query(r.Context(), `
		SELECT m.id, m.channel_id, m.user_id, m.content_type, COALESCE(m.content_html, ''),
		       COALESCE(m.content, '{}'::jsonb), m.link_preview, m.reply_to_id,
		       m.is_pinned, m.deleted_at, m.inserted_at, m.updated_at,
		       u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
		       u.status_emoji, u.status_text, u.global_role, u.is_bot,
		       c.id, c.name, c.slug, s.id, s.name, s.slug
		FROM bookmarks b
		JOIN messages m ON m.id = b.message_id
		JOIN users u ON u.id = m.user_id
		JOIN channels c ON c.id = m.channel_id
		JOIN servers s ON s.id = c.server_id
		JOIN server_members sm ON sm.server_id = s.id AND sm.user_id = $1
		WHERE b.user_id = $1
		  AND m.deleted_at IS NULL
		  AND (sm.permissions & $2) = $2
		ORDER BY b.inserted_at DESC
		LIMIT $3
	`, sess.User.ID, domain.PermViewChannel, limit)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	out := make([]locatedMessageDTO, 0)
	for rows.Next() {
		var item locatedMessageDTO
		var u domain.UserDTO
		if err := rows.Scan(
			&item.ID, &item.ChannelID, &item.UserID, &item.ContentType, &item.ContentHTML,
			&item.Content, &item.LinkPreview, &item.ReplyToID,
			&item.IsPinned, &item.DeletedAt, &item.InsertedAt, &item.UpdatedAt,
			&u.ID, &u.Username, &u.DisplayName, &u.Avatar,
			&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot,
			&item.Channel.ID, &item.Channel.Name, &item.Channel.Slug,
			&item.Server.ID, &item.Server.Name, &item.Server.Slug,
		); err != nil {
			continue
		}
		u.DisplayName = u.EffectiveDisplayName()
		item.Author = &u
		item.MentionedUserIDs = []string{}
		item.ContentHTML = h.sanitizer.Sanitize(item.ContentHTML)
		item.PlainText = stripHTML(item.ContentHTML)
		out = append(out, item)
	}

	WriteOK(w, http.StatusOK, out)
}

// GET /api/v1/channels/{channel_id}/pinned
func (h *DiscoveryHandler) Pinned(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	channelID, ok := ParseUUID(r.PathValue("channel_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_channel_id", nil)
		return
	}

	var mask int32
	err := h.pool.QueryRow(r.Context(), `
		SELECT sm.permissions
		FROM channels c
		JOIN server_members sm ON sm.server_id = c.server_id AND sm.user_id = $2
		WHERE c.id = $1
	`, channelID, sess.User.ID).Scan(&mask)
	if err != nil || !domain.HasPermission(mask, domain.PermViewChannel) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT m.id, m.channel_id, m.user_id, m.content_type, COALESCE(m.content_html, ''),
		       COALESCE(m.content, '{}'::jsonb), m.link_preview, m.reply_to_id,
		       m.is_pinned, m.deleted_at, m.inserted_at, m.updated_at,
		       u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
		       u.status_emoji, u.status_text, u.global_role, u.is_bot
		FROM messages m
		JOIN users u ON u.id = m.user_id
		WHERE m.channel_id = $1 AND m.is_pinned = true AND m.deleted_at IS NULL
		ORDER BY m.inserted_at DESC
		LIMIT 50
	`, channelID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	out := make([]domain.MessageDTO, 0)
	for rows.Next() {
		var m domain.MessageDTO
		var u domain.UserDTO
		if err := rows.Scan(
			&m.ID, &m.ChannelID, &m.UserID, &m.ContentType, &m.ContentHTML,
			&m.Content, &m.LinkPreview, &m.ReplyToID,
			&m.IsPinned, &m.DeletedAt, &m.InsertedAt, &m.UpdatedAt,
			&u.ID, &u.Username, &u.DisplayName, &u.Avatar,
			&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot,
		); err != nil {
			continue
		}
		u.DisplayName = u.EffectiveDisplayName()
		m.Author = &u
		m.MentionedUserIDs = []string{}
		m.ContentHTML = h.sanitizer.Sanitize(m.ContentHTML)
		m.PlainText = stripHTML(m.ContentHTML)
		if len(m.Content) == 0 {
			m.Content = json.RawMessage(`{}`)
		}
		out = append(out, m)
	}

	WriteOK(w, http.StatusOK, out)
}
