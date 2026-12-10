package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/microcosm-cc/bluemonday"

	"xamt-server/internal/auth"
	"xamt-server/internal/bots"
	"xamt-server/internal/domain"
	"xamt-server/internal/preview"
	"xamt-server/internal/ws"
)

type ChatHandler struct {
	pool         *pgxpool.Pool
	tokens       *auth.TokenStore
	hub          *ws.Hub
	sanitizer    *bluemonday.Policy
	botWorker    *bots.Worker
	linkFetcher  *preview.Fetcher
	interactions *InteractionHandler

	// Short-lived in-memory idempotency cache for offline queue replays (X-Idempotency-Key)
	idemMu    sync.Mutex
	idemCache map[string]idemEntry
}

type idemEntry struct {
	msg       domain.MessageDTO
	expiresAt time.Time
}

var htmlTagRe = regexp.MustCompile(`<[^>]+>`)

func NewChatHandler(pool *pgxpool.Pool, tokens *auth.TokenStore, hub *ws.Hub) *ChatHandler {
	p := bluemonday.UGCPolicy()
	p.AllowAttrs("class", "data-mention-id", "data-mention-username", "contenteditable").OnElements("span")
	p.AllowAttrs("class", "data-block-type").OnElements("div", "p")

	return &ChatHandler{
		pool:      pool,
		tokens:    tokens,
		hub:       hub,
		sanitizer: p,
		idemCache: make(map[string]idemEntry),
	}
}

// SetIntegrations wires async bot delivery and link-preview enrichment after construction.
func (h *ChatHandler) SetIntegrations(worker *bots.Worker, fetcher *preview.Fetcher, interactions *InteractionHandler) {
	h.botWorker = worker
	h.linkFetcher = fetcher
	h.interactions = interactions
}

// GET /api/v1/me
func (h *ChatHandler) Me(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)

	var mglIdentity any
	var provider, providerUsername, subject string
	err := h.pool.QueryRow(r.Context(), `
		SELECT provider, COALESCE(provider_username, ''), subject
		FROM user_identities
		WHERE user_id = $1
		LIMIT 1
	`, sess.User.ID).Scan(&provider, &providerUsername, &subject)
	if err == nil {
		mglIdentity = map[string]any{
			"provider":          provider,
			"provider_username": providerUsername,
			"subject":           subject,
		}
	}

	WriteOK(w, http.StatusOK, map[string]any{
		"user":         sess.User,
		"bio":          sess.Bio,
		"mgl_identity": mglIdentity,
	})
}

// DELETE /api/v1/auth/session
func (h *ChatHandler) Logout(w http.ResponseWriter, r *http.Request) {
	hash, err := h.tokens.RevokeSingle(r.Context(), CurrentRawToken(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "logout_failed", nil)
		return
	}
	h.hub.RevokeSession(hash)
	WriteOK(w, http.StatusOK, map[string]any{"revoked": true})
}

// DELETE /api/v1/auth/sessions
func (h *ChatHandler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	hashes, err := h.tokens.RevokeAllForUser(r.Context(), sess.User.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "logout_all_failed", nil)
		return
	}
	for _, hash := range hashes {
		h.hub.RevokeSession(hash)
	}
	WriteOK(w, http.StatusOK, map[string]any{"revoked_count": len(hashes)})
}

// GET /api/v1/servers
func (h *ChatHandler) ListServers(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)

	const q = `
		SELECT s.id, s.name, s.slug, s.description, s.icon, s.visibility,
		       s.owner_id, sm.permissions, s.inserted_at
		FROM servers s
		JOIN server_members sm ON sm.server_id = s.id AND sm.user_id = $1
		ORDER BY s.inserted_at ASC
	`
	rows, err := h.pool.Query(r.Context(), q, sess.User.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	servers := make([]domain.ServerDTO, 0)
	for rows.Next() {
		var s domain.ServerDTO
		var perms int32
		if err := rows.Scan(
			&s.ID, &s.Name, &s.Slug, &s.Description, &s.Icon,
			&s.Visibility, &s.OwnerID, &perms, &s.InsertedAt,
		); err != nil {
			WriteError(w, http.StatusInternalServerError, "scan_error", nil)
			return
		}
		s.ViewerPermissions = &perms
		servers = append(servers, s)
	}

	WriteOK(w, http.StatusOK, servers)
}

// GET /api/v1/servers/{server_id}/channels
func (h *ChatHandler) ListChannels(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok := ParseUUID(r.PathValue("server_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_server_id", nil)
		return
	}

	if !h.canInServer(r.Context(), serverID, sess.User.ID, domain.PermViewChannel) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	const q = `
		SELECT c.id, c.server_id, c.name, c.slug, c.type, c.position,
		       COALESCE(
		           (SELECT MAX(m.inserted_at) FROM messages m
		            WHERE m.channel_id = c.id AND m.deleted_at IS NULL)
		           > COALESCE(cr.last_read_at, to_timestamp(0)),
		           false
		       ) AS has_unread
		FROM channels c
		LEFT JOIN channel_reads cr ON cr.channel_id = c.id AND cr.user_id = $2
		WHERE c.server_id = $1
		ORDER BY c.position ASC, c.inserted_at ASC
	`
	rows, err := h.pool.Query(r.Context(), q, serverID, sess.User.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	channels := make([]domain.ChannelDTO, 0)
	for rows.Next() {
		var ch domain.ChannelDTO
		if err := rows.Scan(&ch.ID, &ch.ServerID, &ch.Name, &ch.Slug, &ch.Type, &ch.Position, &ch.HasUnread); err != nil {
			WriteError(w, http.StatusInternalServerError, "scan_error", nil)
			return
		}
		channels = append(channels, ch)
	}

	WriteOK(w, http.StatusOK, channels)
}

// GET /api/v1/channels/{channel_id}/messages
func (h *ChatHandler) ListMessages(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	channelID, ok := ParseUUID(r.PathValue("channel_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_channel_id", nil)
		return
	}

	if _, allowed := h.channelPermission(r.Context(), channelID, sess.User.ID, domain.PermViewChannel); !allowed {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	limit := ParseIntParam(r.URL.Query().Get("limit"), 50, 1, 100)
	beforeID := r.URL.Query().Get("before_id")

	var rows pgx.Rows
	var err error

	if beforeID != "" {
		if _, ok := ParseUUID(beforeID); !ok {
			WriteError(w, http.StatusBadRequest, "invalid_before_id", nil)
			return
		}
		rows, err = h.pool.Query(r.Context(), `
			SELECT m.id, m.channel_id, m.user_id, m.content_type, COALESCE(m.content_html, ''),
			       COALESCE(m.content, '{}'::jsonb), m.link_preview, m.reply_to_id,
			       m.is_pinned, m.deleted_at, m.inserted_at, m.updated_at,
			       u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
			       u.status_emoji, u.status_text, u.global_role, u.is_bot,
			       EXISTS(SELECT 1 FROM bookmarks b WHERE b.message_id = m.id AND b.user_id = $2)
			FROM messages m
			JOIN users u ON u.id = m.user_id
			WHERE m.channel_id = $1
			  AND (m.inserted_at, m.id) < (SELECT inserted_at, id FROM messages WHERE id = $3)
			ORDER BY m.inserted_at DESC, m.id DESC
			LIMIT $4
		`, channelID, sess.User.ID, beforeID, limit+1)
	} else {
		rows, err = h.pool.Query(r.Context(), `
			SELECT m.id, m.channel_id, m.user_id, m.content_type, COALESCE(m.content_html, ''),
			       COALESCE(m.content, '{}'::jsonb), m.link_preview, m.reply_to_id,
			       m.is_pinned, m.deleted_at, m.inserted_at, m.updated_at,
			       u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
			       u.status_emoji, u.status_text, u.global_role, u.is_bot,
			       EXISTS(SELECT 1 FROM bookmarks b WHERE b.message_id = m.id AND b.user_id = $2)
			FROM messages m
			JOIN users u ON u.id = m.user_id
			WHERE m.channel_id = $1
			ORDER BY m.inserted_at DESC, m.id DESC
			LIMIT $3
		`, channelID, sess.User.ID, limit+1)
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	desc := make([]domain.MessageDTO, 0, limit+1)
	for rows.Next() {
		var m domain.MessageDTO
		var u domain.UserDTO
		var bookmarked bool
		if err := rows.Scan(
			&m.ID, &m.ChannelID, &m.UserID, &m.ContentType, &m.ContentHTML,
			&m.Content, &m.LinkPreview, &m.ReplyToID,
			&m.IsPinned, &m.DeletedAt, &m.InsertedAt, &m.UpdatedAt,
			&u.ID, &u.Username, &u.DisplayName, &u.Avatar,
			&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot,
			&bookmarked,
		); err != nil {
			WriteError(w, http.StatusInternalServerError, "scan_error", nil)
			return
		}
		u.DisplayName = u.EffectiveDisplayName()
		m.Author = &u
		m.MentionedUserIDs = []string{}
		m.IsBookmarkedByMe = &bookmarked
		if m.DeletedAt != nil {
			m.ContentHTML = ""
			m.PlainText = ""
			m.Content = json.RawMessage(`{}`)
			m.LinkPreview = nil
		} else {
			m.ContentHTML = h.sanitizer.Sanitize(m.ContentHTML)
			m.PlainText = stripHTML(m.ContentHTML)
		}
		desc = append(desc, m)
	}

	hasMore := len(desc) > limit
	if hasMore {
		desc = desc[:limit]
	}

	// Reverse to chronological order (oldest -> newest)
	msgs := make([]domain.MessageDTO, len(desc))
	ids := make([]string, len(desc))
	for i := range desc {
		msgs[len(desc)-1-i] = desc[i]
		ids[i] = desc[i].ID
	}

	reactionsMap := h.loadReactions(r.Context(), ids)
	pollsMap := h.loadPolls(r.Context(), ids, sess.User.ID)
	for i := range msgs {
		if rmap, ok := reactionsMap[msgs[i].ID]; ok {
			msgs[i].Reactions = rmap
		} else {
			msgs[i].Reactions = map[string][]string{}
		}
		if pollJSON, ok := pollsMap[msgs[i].ID]; ok {
			msgs[i].Poll = pollJSON
		}
	}

	WriteOK(w, http.StatusOK, map[string]any{
		"messages":  msgs,
		"has_more":  hasMore,
		"has_newer": false,
	})
}

type createMessageRequest struct {
	ContentHTML string          `json:"content_html"`
	ContentJSON json.RawMessage `json:"content_json"`
	ContentType string          `json:"content_type"`
	Images      json.RawMessage `json:"images"`
	URL         string          `json:"url"`
	Duration    int             `json:"duration"`
	ReplyToID   *string         `json:"reply_to_id"`
}

// POST /api/v1/channels/{channel_id}/messages
func (h *ChatHandler) CreateMessage(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	channelID, ok := ParseUUID(r.PathValue("channel_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_channel_id", nil)
		return
	}

	serverID, allowed := h.channelPermission(r.Context(), channelID, sess.User.ID, domain.PermSendMessages)
	if !allowed {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	// Idempotency check for PWA offline queue replays
	idemKey := strings.TrimSpace(r.Header.Get("X-Idempotency-Key"))
	cacheKey := sess.User.ID + ":" + channelID + ":" + idemKey
	if idemKey != "" {
		if cached, hit := h.getIdempotent(cacheKey); hit {
			WriteOK(w, http.StatusCreated, cached)
			return
		}
	}

	var req createMessageRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	contentType := req.ContentType
	if contentType == "" {
		contentType = "rich_text"
	}
	cleanHTML := h.sanitizer.Sanitize(req.ContentHTML)
	plain := stripHTML(cleanHTML)

	if (contentType == "rich_text" || contentType == "plain_text") && plain == "" {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_content", nil)
		return
	}

	contentMap := map[string]any{"type": contentType}
	switch contentType {
	case "gallery":
		contentMap["images"] = req.Images
	case "audio":
		contentMap["url"] = req.URL
		if req.Duration > 0 && req.Duration <= 60 {
			contentMap["duration"] = req.Duration
		}
	}
	contentBytes, _ := json.Marshal(contentMap)

	msgID := uuid.NewString()
	now := time.Now().UTC()

	const insertQ = `
		INSERT INTO messages (
			id, channel_id, user_id, content, content_type, content_html,
			search_text, reply_to_id, is_pinned, inserted_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, false, $9, $9)
	`
	if _, err := h.pool.Exec(
		r.Context(), insertQ,
		msgID, channelID, sess.User.ID, contentBytes, contentType,
		cleanHTML, strings.ToLower(plain), req.ReplyToID, now,
	); err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "insert_failed", nil)
		return
	}

	author := sess.User
	dto := domain.MessageDTO{
		ID:               msgID,
		ChannelID:        channelID,
		UserID:           sess.User.ID,
		Author:           &author,
		ContentType:      contentType,
		ContentHTML:      cleanHTML,
		PlainText:        plain,
		Content:          contentBytes,
		ReplyToID:        req.ReplyToID,
		MentionedUserIDs: []string{},
		IsPinned:         false,
		InsertedAt:       now,
		UpdatedAt:        now,
	}

	if idemKey != "" {
		h.putIdempotent(cacheKey, dto)
	}

	// Broadcast immediately to all subscribed WebSocket clients
	h.hub.BroadcastEvent("channel:"+channelID, "message.created", dto)

	// Dispatch webhook event to subscribed bots (skip bot-authored loops)
	if h.botWorker != nil && !sess.User.IsBot {
		go func(sid, cid string, msg domain.MessageDTO) {
			evCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = h.botWorker.DispatchServerEvent(evCtx, sid, cid, "message.created", map[string]any{
				"server_id":  sid,
				"channel_id": cid,
				"message":    msg,
			})
		}(serverID, channelID, dto)
	}

	// Fetch OpenGraph / video embed preview asynchronously
	if h.linkFetcher != nil && !sess.User.IsBot && plain != "" {
		h.linkFetcher.Enqueue(channelID, msgID, plain, func(evCtx context.Context, mid string) {
			if h.interactions == nil {
				return
			}
			if updated, err := h.interactions.loadMessageDTO(evCtx, mid); err == nil {
				h.hub.BroadcastEvent("channel:"+channelID, "message.updated", updated)
			}
		})
	}

	WriteOK(w, http.StatusCreated, dto)
}

func (h *ChatHandler) canInServer(ctx context.Context, serverID, userID string, perm int32) bool {
	var mask int32
	err := h.pool.QueryRow(
		ctx,
		`SELECT permissions FROM server_members WHERE server_id = $1 AND user_id = $2`,
		serverID, userID,
	).Scan(&mask)
	if err != nil {
		return false
	}
	return domain.HasPermission(mask, perm)
}

func (h *ChatHandler) channelPermission(ctx context.Context, channelID, userID string, perm int32) (string, bool) {
	var serverID string
	var mask int32
	err := h.pool.QueryRow(ctx, `
		SELECT c.server_id, sm.permissions
		FROM channels c
		JOIN server_members sm ON sm.server_id = c.server_id AND sm.user_id = $2
		WHERE c.id = $1
	`, channelID, userID).Scan(&serverID, &mask)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false
		}
		return "", false
	}
	return serverID, domain.HasPermission(mask, perm)
}

func (h *ChatHandler) loadReactions(ctx context.Context, messageIDs []string) map[string]map[string][]string {
	out := make(map[string]map[string][]string)
	if len(messageIDs) == 0 {
		return out
	}

	rows, err := h.pool.Query(ctx, `
		SELECT message_id, emoji, user_id
		FROM message_reactions
		WHERE message_id = ANY($1)
		ORDER BY inserted_at ASC
	`, messageIDs)
	if err != nil {
		return out
	}
	defer rows.Close()

	for rows.Next() {
		var mid, emoji, uid string
		if err := rows.Scan(&mid, &emoji, &uid); err != nil {
			continue
		}
		if out[mid] == nil {
			out[mid] = make(map[string][]string)
		}
		out[mid][emoji] = append(out[mid][emoji], uid)
	}
	return out
}

func (h *ChatHandler) loadPolls(ctx context.Context, messageIDs []string, viewerID string) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage)
	if len(messageIDs) == 0 {
		return out
	}

	rows, err := h.pool.Query(ctx, `
		SELECT p.id, p.message_id, p.question, p.allow_multiple, p.results_open,
		       o.id, o.text, o.position, o.votes_count
		FROM polls p
		JOIN poll_options o ON o.poll_id = p.id
		WHERE p.message_id = ANY($1)
		ORDER BY p.message_id, o.position ASC
	`, messageIDs)
	if err != nil {
		return out
	}
	defer rows.Close()

	type pollAcc struct {
		ID             string
		MessageID      string
		Question       string
		AllowMultiple  bool
		ResultsOpen    bool
		Options        []map[string]any
	}
	byMsg := make(map[string]*pollAcc)
	pollIDs := make([]string, 0)

	for rows.Next() {
		var pollID, msgID, question, optID, optText string
		var allowMultiple, resultsOpen bool
		var position, votesCount int32
		if err := rows.Scan(
			&pollID, &msgID, &question, &allowMultiple, &resultsOpen,
			&optID, &optText, &position, &votesCount,
		); err != nil {
			continue
		}
		acc, ok := byMsg[msgID]
		if !ok {
			acc = &pollAcc{
				ID:            pollID,
				MessageID:     msgID,
				Question:      question,
				AllowMultiple: allowMultiple,
				ResultsOpen:   resultsOpen,
				Options:       make([]map[string]any, 0),
			}
			byMsg[msgID] = acc
			pollIDs = append(pollIDs, pollID)
		}
		acc.Options = append(acc.Options, map[string]any{
			"id":          optID,
			"text":        optText,
			"position":    position,
			"votes_count": votesCount,
		})
	}

	selectedByPoll := make(map[string][]string)
	if len(pollIDs) > 0 {
		sRows, err := h.pool.Query(ctx, `
			SELECT poll_id, poll_option_id
			FROM poll_votes
			WHERE user_id = $1 AND poll_id = ANY($2)
		`, viewerID, pollIDs)
		if err == nil {
			defer sRows.Close()
			for sRows.Next() {
				var pid, oid string
				if sRows.Scan(&pid, &oid) == nil {
					selectedByPoll[pid] = append(selectedByPoll[pid], oid)
				}
			}
		}
	}

	for msgID, acc := range byMsg {
		selected := selectedByPoll[acc.ID]
		if selected == nil {
			selected = []string{}
		}
		raw, err := json.Marshal(map[string]any{
			"id":                  acc.ID,
			"message_id":          acc.MessageID,
			"question":            acc.Question,
			"allow_multiple":      acc.AllowMultiple,
			"results_open":        acc.ResultsOpen,
			"options":             acc.Options,
			"selected_option_ids": selected,
		})
		if err == nil {
			out[msgID] = raw
		}
	}
	return out
}

func (h *ChatHandler) getIdempotent(key string) (domain.MessageDTO, bool) {
	h.idemMu.Lock()
	defer h.idemMu.Unlock()
	entry, ok := h.idemCache[key]
	if !ok || time.Now().After(entry.expiresAt) {
		delete(h.idemCache, key)
		return domain.MessageDTO{}, false
	}
	return entry.msg, true
}

func (h *ChatHandler) putIdempotent(key string, msg domain.MessageDTO) {
	h.idemMu.Lock()
	defer h.idemMu.Unlock()
	now := time.Now()
	if len(h.idemCache) > 2000 {
		for k, v := range h.idemCache {
			if now.After(v.expiresAt) {
				delete(h.idemCache, k)
			}
		}
	}
	h.idemCache[key] = idemEntry{msg: msg, expiresAt: now.Add(10 * time.Minute)}
}

func stripHTML(html string) string {
	return strings.TrimSpace(htmlTagRe.ReplaceAllString(html, ""))
}
