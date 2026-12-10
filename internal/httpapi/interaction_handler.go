package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/microcosm-cc/bluemonday"

	"xamt-server/internal/domain"
	"xamt-server/internal/ws"
)

var allowedReactions = []string{"👍", "❤️", "😂", "🎉"}

type InteractionHandler struct {
	pool      *pgxpool.Pool
	hub       *ws.Hub
	sanitizer *bluemonday.Policy
}

func NewInteractionHandler(pool *pgxpool.Pool, hub *ws.Hub) *InteractionHandler {
	p := bluemonday.UGCPolicy()
	p.AllowAttrs("class", "data-mention-id", "data-mention-username", "contenteditable").OnElements("span")
	p.AllowAttrs("class", "data-block-type").OnElements("div", "p")
	return &InteractionHandler{pool: pool, hub: hub, sanitizer: p}
}

type msgContext struct {
	ID         string
	ChannelID  string
	ServerID   string
	UserID     string
	IsPinned   bool
	DeletedAt  *time.Time
	ViewerPerm int32
}

func (h *InteractionHandler) loadMessageContext(ctx context.Context, messageID, viewerID string) (*msgContext, error) {
	var mc msgContext
	err := h.pool.QueryRow(ctx, `
		SELECT m.id, m.channel_id, c.server_id, m.user_id, m.is_pinned, m.deleted_at,
		       COALESCE(sm.permissions, 0)
		FROM messages m
		JOIN channels c ON c.id = m.channel_id
		LEFT JOIN server_members sm ON sm.server_id = c.server_id AND sm.user_id = $2
		WHERE m.id = $1
	`, messageID, viewerID).Scan(
		&mc.ID, &mc.ChannelID, &mc.ServerID, &mc.UserID, &mc.IsPinned, &mc.DeletedAt, &mc.ViewerPerm,
	)
	if err != nil {
		return nil, err
	}
	return &mc, nil
}

func (h *InteractionHandler) loadMessageDTO(ctx context.Context, messageID string) (domain.MessageDTO, error) {
	var m domain.MessageDTO
	var u domain.UserDTO
	err := h.pool.QueryRow(ctx, `
		SELECT m.id, m.channel_id, m.user_id, m.content_type, COALESCE(m.content_html, ''),
		       COALESCE(m.content, '{}'::jsonb), m.link_preview, m.reply_to_id,
		       m.is_pinned, m.deleted_at, m.inserted_at, m.updated_at,
		       u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
		       u.status_emoji, u.status_text, u.global_role, u.is_bot
		FROM messages m
		JOIN users u ON u.id = m.user_id
		WHERE m.id = $1
	`, messageID).Scan(
		&m.ID, &m.ChannelID, &m.UserID, &m.ContentType, &m.ContentHTML,
		&m.Content, &m.LinkPreview, &m.ReplyToID,
		&m.IsPinned, &m.DeletedAt, &m.InsertedAt, &m.UpdatedAt,
		&u.ID, &u.Username, &u.DisplayName, &u.Avatar,
		&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot,
	)
	if err != nil {
		return domain.MessageDTO{}, err
	}
	u.DisplayName = u.EffectiveDisplayName()
	m.Author = &u
	m.MentionedUserIDs = []string{}
	if m.DeletedAt != nil {
		m.ContentHTML = ""
		m.PlainText = ""
		m.Content = json.RawMessage(`{}`)
		m.LinkPreview = nil
	} else {
		m.ContentHTML = h.sanitizer.Sanitize(m.ContentHTML)
		m.PlainText = stripHTML(m.ContentHTML)
	}
	return m, nil
}

// PATCH /api/v1/messages/{message_id}
func (h *InteractionHandler) UpdateMessage(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	msgID, ok := ParseUUID(r.PathValue("message_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_message_id", nil)
		return
	}

	mc, err := h.loadMessageContext(r.Context(), msgID, sess.User.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "message_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if mc.UserID != sess.User.ID || !domain.HasPermission(mc.ViewerPerm, domain.PermViewChannel) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	if mc.DeletedAt != nil {
		WriteError(w, http.StatusGone, "message_deleted", nil)
		return
	}

	var body struct {
		ContentHTML string `json:"content_html"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	cleanHTML := h.sanitizer.Sanitize(body.ContentHTML)
	plain := stripHTML(cleanHTML)
	if plain == "" {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_content", nil)
		return
	}

	_, err = h.pool.Exec(r.Context(), `
		UPDATE messages
		SET content_html = $2, search_text = $3, updated_at = NOW()
		WHERE id = $1
	`, msgID, cleanHTML, strings.ToLower(plain))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "update_failed", nil)
		return
	}

	dto, err := h.loadMessageDTO(r.Context(), msgID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	h.hub.BroadcastEvent("channel:"+mc.ChannelID, "message.updated", dto)
	WriteOK(w, http.StatusOK, dto)
}

// DELETE /api/v1/messages/{message_id}
func (h *InteractionHandler) DeleteMessage(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	msgID, ok := ParseUUID(r.PathValue("message_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_message_id", nil)
		return
	}

	mc, err := h.loadMessageContext(r.Context(), msgID, sess.User.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "message_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	canDelete := mc.UserID == sess.User.ID || domain.HasPermission(mc.ViewerPerm, domain.PermManageMessages)
	if !canDelete {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	if mc.DeletedAt != nil {
		WriteError(w, http.StatusGone, "message_deleted", nil)
		return
	}

	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&body)

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	if _, err := tx.Exec(r.Context(), `
		UPDATE messages SET deleted_at = NOW(), is_pinned = false, updated_at = NOW() WHERE id = $1
	`, msgID); err != nil {
		WriteError(w, http.StatusInternalServerError, "delete_failed", nil)
		return
	}

	// Moderator deleting someone else's message → audit_logs (matches Xamt.Moderation.AuditLog)
	if mc.UserID != sess.User.ID {
		reason := strings.TrimSpace(body.Reason)
		var reasonPtr *string
		if reason != "" {
			reasonPtr = &reason
		}
		metaBytes, _ := json.Marshal(map[string]any{
			"channel_id": mc.ChannelID,
		})
		_, _ = tx.Exec(r.Context(), `
			INSERT INTO audit_logs (
				id, server_id, actor_id, target_user_id, target_resource_id,
				action, reason, metadata, inserted_at
			)
			VALUES ($1, $2, $3, $4, $5, 'message_deleted', $6, $7, NOW())
		`, uuid.NewString(), mc.ServerID, sess.User.ID, mc.UserID, mc.ID, reasonPtr, metaBytes)
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "delete_failed", nil)
		return
	}

	dto, err := h.loadMessageDTO(r.Context(), msgID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	h.hub.BroadcastEvent("channel:"+mc.ChannelID, "message.deleted", dto)
	WriteOK(w, http.StatusOK, dto)
}

// POST /api/v1/messages/{message_id}/reactions
func (h *InteractionHandler) ToggleReaction(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	msgID, ok := ParseUUID(r.PathValue("message_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_message_id", nil)
		return
	}

	var body struct {
		Emoji string `json:"emoji"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024)).Decode(&body); err != nil ||
		!slices.Contains(allowedReactions, body.Emoji) {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_reaction", nil)
		return
	}

	mc, err := h.loadMessageContext(r.Context(), msgID, sess.User.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "message_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if !domain.HasPermission(mc.ViewerPerm, domain.PermViewChannel) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	if mc.DeletedAt != nil {
		WriteError(w, http.StatusGone, "message_deleted", nil)
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		DELETE FROM message_reactions WHERE message_id = $1 AND user_id = $2 AND emoji = $3
	`, msgID, sess.User.ID, body.Emoji)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if tag.RowsAffected() == 0 {
		_, err = h.pool.Exec(r.Context(), `
			INSERT INTO message_reactions (id, message_id, user_id, emoji, inserted_at, updated_at)
			VALUES ($1, $2, $3, $4, NOW(), NOW())
			ON CONFLICT DO NOTHING
		`, uuid.NewString(), msgID, sess.User.ID, body.Emoji)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "db_error", nil)
			return
		}
	}

	summary := make(map[string][]string)
	rows, err := h.pool.Query(r.Context(), `SELECT emoji, user_id FROM message_reactions WHERE message_id = $1`, msgID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var em, uid string
			if rows.Scan(&em, &uid) == nil {
				summary[em] = append(summary[em], uid)
			}
		}
	}

	payload := map[string]any{"message_id": msgID, "summary": summary}
	h.hub.BroadcastEvent("channel:"+mc.ChannelID, "reaction.changed", payload)
	WriteOK(w, http.StatusOK, payload)
}

// POST /api/v1/messages/{message_id}/pin
func (h *InteractionHandler) TogglePin(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	msgID, ok := ParseUUID(r.PathValue("message_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_message_id", nil)
		return
	}

	mc, err := h.loadMessageContext(r.Context(), msgID, sess.User.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "message_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if !domain.HasPermission(mc.ViewerPerm, domain.PermManageMessages) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	if mc.DeletedAt != nil {
		WriteError(w, http.StatusGone, "message_deleted", nil)
		return
	}

	nextPinned := !mc.IsPinned
	if _, err := h.pool.Exec(r.Context(), `UPDATE messages SET is_pinned = $2 WHERE id = $1`, msgID, nextPinned); err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	payload := map[string]any{"message_id": msgID, "is_pinned": nextPinned}
	h.hub.BroadcastEvent("channel:"+mc.ChannelID, "message.pinned", payload)
	WriteOK(w, http.StatusOK, payload)
}

// POST /api/v1/messages/{message_id}/bookmark
func (h *InteractionHandler) ToggleBookmark(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	msgID, ok := ParseUUID(r.PathValue("message_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_message_id", nil)
		return
	}

	mc, err := h.loadMessageContext(r.Context(), msgID, sess.User.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "message_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if !domain.HasPermission(mc.ViewerPerm, domain.PermViewChannel) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	if mc.DeletedAt != nil {
		WriteError(w, http.StatusGone, "message_deleted", nil)
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		DELETE FROM bookmarks WHERE message_id = $1 AND user_id = $2
	`, msgID, sess.User.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	bookmarked := false
	if tag.RowsAffected() == 0 {
		_, err = h.pool.Exec(r.Context(), `
			INSERT INTO bookmarks (id, message_id, user_id, inserted_at, updated_at)
			VALUES ($1, $2, $3, NOW(), NOW())
			ON CONFLICT DO NOTHING
		`, uuid.NewString(), msgID, sess.User.ID)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "db_error", nil)
			return
		}
		bookmarked = true
	}

	WriteOK(w, http.StatusOK, map[string]any{
		"message_id":          msgID,
		"is_bookmarked_by_me": bookmarked,
	})
}

// POST /api/v1/channels/{channel_id}/polls
func (h *InteractionHandler) CreatePoll(w http.ResponseWriter, r *http.Request) {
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
	if err != nil || !domain.HasPermission(mask, domain.PermSendMessages) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var body struct {
		Question      string   `json:"question"`
		Options       []string `json:"options"`
		AllowMultiple bool     `json:"allow_multiple"`
		ResultsOpen   *bool    `json:"results_open"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	question := strings.TrimSpace(body.Question)
	cleanOpts := make([]string, 0, len(body.Options))
	for _, opt := range body.Options {
		if t := strings.TrimSpace(opt); t != "" {
			cleanOpts = append(cleanOpts, t)
		}
	}
	if question == "" || len(cleanOpts) < 2 || len(cleanOpts) > 10 {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_poll", nil)
		return
	}
	resultsOpen := true
	if body.ResultsOpen != nil {
		resultsOpen = *body.ResultsOpen
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	msgID := uuid.NewString()
	pollID := uuid.NewString()
	now := time.Now().UTC()
	contentBytes, _ := json.Marshal(map[string]any{"type": "poll", "question": question})

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO messages (id, channel_id, user_id, content, content_type, content_html, search_text, is_pinned, inserted_at, updated_at)
		VALUES ($1, $2, $3, $4, 'poll', $5, $6, false, $7, $7)
	`, msgID, channelID, sess.User.ID, contentBytes, h.sanitizer.Sanitize(question), strings.ToLower(question), now); err != nil {
		WriteError(w, http.StatusInternalServerError, "poll_create_failed", nil)
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO polls (id, message_id, question, allow_multiple, results_open, inserted_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6)
	`, pollID, msgID, question, body.AllowMultiple, resultsOpen, now); err != nil {
		WriteError(w, http.StatusInternalServerError, "poll_create_failed", nil)
		return
	}

	optionDTOs := make([]map[string]any, 0, len(cleanOpts))
	for idx, text := range cleanOpts {
		optID := uuid.NewString()
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO poll_options (id, poll_id, text, position, votes_count)
			VALUES ($1, $2, $3, $4, 0)
		`, optID, pollID, text, idx); err != nil {
			WriteError(w, http.StatusInternalServerError, "poll_create_failed", nil)
			return
		}
		optionDTOs = append(optionDTOs, map[string]any{
			"id":          optID,
			"text":        text,
			"votes_count": 0,
			"position":    idx,
		})
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "poll_create_failed", nil)
		return
	}

	dto, _ := h.loadMessageDTO(r.Context(), msgID)
	pollJSON, _ := json.Marshal(map[string]any{
		"id":                  pollID,
		"message_id":          msgID,
		"question":            question,
		"allow_multiple":      body.AllowMultiple,
		"results_open":        resultsOpen,
		"options":             optionDTOs,
		"selected_option_ids": []string{},
	})
	dto.Poll = pollJSON

	h.hub.BroadcastEvent("channel:"+channelID, "message.created", dto)
	WriteOK(w, http.StatusCreated, dto)
}

// POST /api/v1/polls/{poll_id}/vote
func (h *InteractionHandler) VotePoll(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	pollID, ok := ParseUUID(r.PathValue("poll_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return
	}

	var body struct {
		OptionID string `json:"option_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}
	optionID, ok := ParseUUID(body.OptionID)
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return
	}

	var messageID, channelID string
	var allowMultiple bool
	var deletedAt *time.Time
	var mask int32
	err := h.pool.QueryRow(r.Context(), `
		SELECT p.message_id, m.channel_id, p.allow_multiple, m.deleted_at, COALESCE(sm.permissions, 0)
		FROM polls p
		JOIN messages m ON m.id = p.message_id
		JOIN channels c ON c.id = m.channel_id
		LEFT JOIN server_members sm ON sm.server_id = c.server_id AND sm.user_id = $2
		WHERE p.id = $1
	`, pollID, sess.User.ID).Scan(&messageID, &channelID, &allowMultiple, &deletedAt, &mask)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "poll_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if !domain.HasPermission(mask, domain.PermViewChannel) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	if deletedAt != nil {
		WriteError(w, http.StatusGone, "message_deleted", nil)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	var validOpt bool
	_ = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM poll_options WHERE id = $1 AND poll_id = $2)`, optionID, pollID).Scan(&validOpt)
	if !validOpt {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_option", nil)
		return
	}

	tag, err := tx.Exec(r.Context(), `
		DELETE FROM poll_votes WHERE poll_id = $1 AND poll_option_id = $2 AND user_id = $3
	`, pollID, optionID, sess.User.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "vote_failed", nil)
		return
	}

	if tag.RowsAffected() == 0 {
		if !allowMultiple {
			_, _ = tx.Exec(r.Context(), `DELETE FROM poll_votes WHERE poll_id = $1 AND user_id = $2`, pollID, sess.User.ID)
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO poll_votes (id, poll_id, poll_option_id, user_id, inserted_at)
			VALUES ($1, $2, $3, $4, NOW())
			ON CONFLICT DO NOTHING
		`, uuid.NewString(), pollID, optionID, sess.User.ID); err != nil {
			WriteError(w, http.StatusInternalServerError, "vote_failed", nil)
			return
		}
	}

	// Keep denormalized votes_count in sync with Phoenix Polls.recount_votes/2
	if _, err := tx.Exec(r.Context(), `
		UPDATE poll_options o
		SET votes_count = (
			SELECT COUNT(*)::int FROM poll_votes v WHERE v.poll_option_id = o.id
		)
		WHERE o.poll_id = $1
	`, pollID); err != nil {
		WriteError(w, http.StatusInternalServerError, "vote_failed", nil)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "vote_failed", nil)
		return
	}

	options, selected := h.loadPollTallies(r.Context(), pollID, sess.User.ID)
	payload := map[string]any{
		"channel_id": channelID,
		"message_id": messageID,
		"user_id":    sess.User.ID,
		"poll": map[string]any{
			"id":                  pollID,
			"options":             options,
			"selected_option_ids": selected,
		},
	}

	h.hub.BroadcastEvent("channel:"+channelID, "poll.updated", payload)
	WriteOK(w, http.StatusOK, payload)
}

// GET /api/v1/polls/{poll_id}/details
func (h *InteractionHandler) PollDetails(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	pollID, ok := ParseUUID(r.PathValue("poll_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_poll_id", nil)
		return
	}

	var messageID, authorID, question string
	var allowMultiple, resultsOpen bool
	var mask int32
	err := h.pool.QueryRow(r.Context(), `
		SELECT p.message_id, m.user_id, p.question, p.allow_multiple, p.results_open,
		       COALESCE(sm.permissions, 0)
		FROM polls p
		JOIN messages m ON m.id = p.message_id
		JOIN channels c ON c.id = m.channel_id
		LEFT JOIN server_members sm ON sm.server_id = c.server_id AND sm.user_id = $2
		WHERE p.id = $1
	`, pollID, sess.User.ID).Scan(&messageID, &authorID, &question, &allowMultiple, &resultsOpen, &mask)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "poll_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if !domain.HasPermission(mask, domain.PermViewChannel) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	if !resultsOpen && authorID != sess.User.ID {
		WriteError(w, http.StatusForbidden, "results_closed", nil)
		return
	}

	optRows, err := h.pool.Query(r.Context(), `
		SELECT id, text, position FROM poll_options WHERE poll_id = $1 ORDER BY position ASC
	`, pollID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer optRows.Close()

	type voterDTO struct {
		ID          string  `json:"id"`
		Username    string  `json:"username"`
		DisplayName *string `json:"display_name"`
		Avatar      *string `json:"avatar"`
		StatusEmoji *string `json:"status_emoji"`
		StatusText  *string `json:"status_text"`
	}
	type optionDetail struct {
		ID         string     `json:"id"`
		Text       string     `json:"text"`
		Position   int32      `json:"position"`
		VotesCount int        `json:"votes_count"`
		Voters     []voterDTO `json:"voters"`
	}

	var opts []*optionDetail
	byID := make(map[string]*optionDetail)
	for optRows.Next() {
		o := &optionDetail{Voters: []voterDTO{}}
		if optRows.Scan(&o.ID, &o.Text, &o.Position) == nil {
			opts = append(opts, o)
			byID[o.ID] = o
		}
	}

	voteRows, err := h.pool.Query(r.Context(), `
		SELECT pv.poll_option_id, u.id, u.username, u.display_name, u.avatar, u.status_emoji, u.status_text
		FROM poll_votes pv
		JOIN users u ON u.id = pv.user_id
		WHERE pv.poll_id = $1
		ORDER BY pv.inserted_at ASC
	`, pollID)
	totalVotes := 0
	if err == nil {
		defer voteRows.Close()
		for voteRows.Next() {
			var optID string
			var v voterDTO
			if voteRows.Scan(&optID, &v.ID, &v.Username, &v.DisplayName, &v.Avatar, &v.StatusEmoji, &v.StatusText) == nil {
				if o, exists := byID[optID]; exists {
					o.Voters = append(o.Voters, v)
					o.VotesCount++
					totalVotes++
				}
			}
		}
	}

	WriteOK(w, http.StatusOK, map[string]any{
		"id":             pollID,
		"message_id":     messageID,
		"author_id":      authorID,
		"question":       question,
		"allow_multiple": allowMultiple,
		"results_open":   resultsOpen,
		"total_votes":    totalVotes,
		"options":        opts,
	})
}

func (h *InteractionHandler) loadPollTallies(ctx context.Context, pollID, viewerID string) ([]map[string]any, []string) {
	rows, err := h.pool.Query(ctx, `
		SELECT o.id, o.text, o.position, o.votes_count
		FROM poll_options o
		WHERE o.poll_id = $1
		ORDER BY o.position ASC
	`, pollID)
	options := make([]map[string]any, 0)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, text string
			var pos, count int32
			if rows.Scan(&id, &text, &pos, &count) == nil {
				options = append(options, map[string]any{
					"id":          id,
					"text":        text,
					"position":    pos,
					"votes_count": count,
				})
			}
		}
	}

	selected := make([]string, 0)
	sRows, err := h.pool.Query(ctx, `SELECT poll_option_id FROM poll_votes WHERE poll_id = $1 AND user_id = $2`, pollID, viewerID)
	if err == nil {
		defer sRows.Close()
		for sRows.Next() {
			var oid string
			if sRows.Scan(&oid) == nil {
				selected = append(selected, oid)
			}
		}
	}
	return options, selected
}
