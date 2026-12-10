package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/microcosm-cc/bluemonday"

	"xamt-server/internal/domain"
	"xamt-server/internal/ws"
)

type botContextKey string

const botPrincipalKey botContextKey = "xamt_bot_principal"

type BotPrincipal struct {
	InstallationID    string
	ServerID          string
	BotID             string
	BotUser           domain.UserDTO
	GrantedScopes     []string
	AllowedChannelIDs []string
}

type BotAPIHandler struct {
	pool      *pgxpool.Pool
	hub       *ws.Hub
	sanitizer *bluemonday.Policy
}

func NewBotAPIHandler(pool *pgxpool.Pool, hub *ws.Hub) *BotAPIHandler {
	p := bluemonday.UGCPolicy()
	p.AllowAttrs("class", "data-mention-id", "data-mention-username", "contenteditable").OnElements("span")
	p.AllowAttrs("class", "data-block-type").OnElements("div", "p")
	return &BotAPIHandler{pool: pool, hub: hub, sanitizer: p}
}

func (h *BotAPIHandler) RequireBotAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr := r.Header.Get("Authorization")
		if !strings.HasPrefix(hdr, "Bearer ") {
			WriteError(w, http.StatusUnauthorized, "unauthorized", nil)
			return
		}
		raw := strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
		if !strings.HasPrefix(raw, botTokenPrefix) {
			WriteError(w, http.StatusUnauthorized, "unauthorized", nil)
			return
		}

		sum := sha256.Sum256([]byte(raw))
		var p BotPrincipal
		err := h.pool.QueryRow(r.Context(), `
			SELECT bi.id, bi.server_id, b.id,
			       COALESCE(bi.granted_scopes, '{}'), COALESCE(bi.allowed_channel_ids::text[], '{}'),
			       u.id, u.username, COALESCE(u.display_name, ''), u.avatar, u.global_role, u.is_bot
			FROM bot_tokens bt
			JOIN bot_installations bi ON bi.id = bt.bot_installation_id
			JOIN bots b ON b.id = bt.bot_id
			JOIN users u ON u.id = b.bot_user_id
			WHERE bt.token_hash = $1
			  AND bt.revoked_at IS NULL
			  AND bi.status = 'enabled'
			  AND bi.uninstalled_at IS NULL
			  AND b.status = 'active'
			LIMIT 1
		`, sum[:]).Scan(
			&p.InstallationID, &p.ServerID, &p.BotID, &p.GrantedScopes, &p.AllowedChannelIDs,
			&p.BotUser.ID, &p.BotUser.Username, &p.BotUser.DisplayName, &p.BotUser.Avatar,
			&p.BotUser.GlobalRole, &p.BotUser.IsBot,
		)
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "unauthorized", nil)
			return
		}
		p.BotUser.DisplayName = p.BotUser.EffectiveDisplayName()

		_, _ = h.pool.Exec(r.Context(), `UPDATE bot_tokens SET last_used_at = NOW() WHERE token_hash = $1`, sum[:])

		ctx := context.WithValue(r.Context(), botPrincipalKey, &p)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func currentBot(r *http.Request) *BotPrincipal {
	p, _ := r.Context().Value(botPrincipalKey).(*BotPrincipal)
	return p
}

// GET /api/v1/bot/me
func (h *BotAPIHandler) Me(w http.ResponseWriter, r *http.Request) {
	p := currentBot(r)
	WriteOK(w, http.StatusOK, map[string]any{
		"bot_id":              p.BotID,
		"installation_id":     p.InstallationID,
		"server_id":           p.ServerID,
		"user":                p.BotUser,
		"granted_scopes":      p.GrantedScopes,
		"allowed_channel_ids": p.AllowedChannelIDs,
	})
}

// POST /api/v1/bot/channels/{channel_id}/messages
func (h *BotAPIHandler) SendMessage(w http.ResponseWriter, r *http.Request) {
	p := currentBot(r)
	if !slices.Contains(p.GrantedScopes, "channel.messages.send") {
		WriteError(w, http.StatusForbidden, "missing_scope", nil)
		return
	}

	channelID, ok := ParseUUID(r.PathValue("channel_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_channel_id", nil)
		return
	}

	var chServerID string
	err := h.pool.QueryRow(r.Context(), `SELECT server_id FROM channels WHERE id = $1`, channelID).Scan(&chServerID)
	if err != nil || chServerID != p.ServerID {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	if len(p.AllowedChannelIDs) > 0 && !slices.Contains(p.AllowedChannelIDs, channelID) {
		WriteError(w, http.StatusForbidden, "channel_not_allowed", nil)
		return
	}

	var body struct {
		ContentHTML string           `json:"content_html"`
		Text        string           `json:"text"`
		ReplyToID   *string          `json:"reply_to_id"`
		Metadata    map[string]any   `json:"metadata"`
		Actions     []map[string]any `json:"actions"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	rawHTML := strings.TrimSpace(body.ContentHTML)
	if rawHTML == "" && strings.TrimSpace(body.Text) != "" {
		rawHTML = "<p>" + strings.TrimSpace(body.Text) + "</p>"
	}
	cleanHTML := h.sanitizer.Sanitize(rawHTML)
	plain := stripHTML(cleanHTML)
	if plain == "" {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_content", nil)
		return
	}

	contentMap := map[string]any{"type": "rich_text"}
	if len(body.Metadata) > 0 {
		contentMap["metadata"] = body.Metadata
	}
	if len(body.Actions) > 0 {
		contentMap["actions"] = body.Actions
	}
	contentBytes, _ := json.Marshal(contentMap)

	msgID := uuid.NewString()
	now := time.Now().UTC()

	if _, err := h.pool.Exec(r.Context(), `
		INSERT INTO messages (
			id, channel_id, user_id, content, content_type, content_html,
			search_text, reply_to_id, is_pinned, inserted_at, updated_at
		)
		VALUES ($1, $2, $3, $4, 'rich_text', $5, $6, $7, false, $8, $8)
	`, msgID, channelID, p.BotUser.ID, contentBytes, cleanHTML, strings.ToLower(plain), body.ReplyToID, now); err != nil {
		WriteError(w, http.StatusInternalServerError, "insert_failed", nil)
		return
	}

	author := p.BotUser
	dto := domain.MessageDTO{
		ID:               msgID,
		ChannelID:        channelID,
		UserID:           p.BotUser.ID,
		Author:           &author,
		ContentType:      "rich_text",
		ContentHTML:      cleanHTML,
		PlainText:        plain,
		Content:          contentBytes,
		ReplyToID:        body.ReplyToID,
		MentionedUserIDs: []string{},
		IsPinned:         false,
		InsertedAt:       now,
		UpdatedAt:        now,
	}

	h.hub.BroadcastEvent("channel:"+channelID, "message.created", dto)
	WriteOK(w, http.StatusCreated, dto)
}
