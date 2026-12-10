package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt-server/internal/bots"
	"xamt-server/internal/config"
	"xamt-server/internal/domain"
	"xamt-server/internal/netguard"
	"xamt-server/internal/ws"
)

const botTokenPrefix = "xamt_bot_"

type BotManagerHandler struct {
	cfg          *config.Config
	pool         *pgxpool.Pool
	hub          *ws.Hub
	worker       *bots.Worker
	interactions *InteractionHandler
}

func NewBotManagerHandler(
	cfg *config.Config,
	pool *pgxpool.Pool,
	hub *ws.Hub,
	worker *bots.Worker,
	interactions *InteractionHandler,
) *BotManagerHandler {
	return &BotManagerHandler{
		cfg:          cfg,
		pool:         pool,
		hub:          hub,
		worker:       worker,
		interactions: interactions,
	}
}

type botInstallationDTO struct {
	ID                string   `json:"id"`
	ServerID          string   `json:"server_id"`
	Status            string   `json:"status"`
	GrantedScopes     []string `json:"granted_scopes"`
	AllowedChannelIDs []string `json:"allowed_channel_ids"`
	SubscribedEvents  []string `json:"subscribed_events"`
	TokenPrefix       *string  `json:"token_prefix"`
	Bot               struct {
		ID            string  `json:"id"`
		Name          string  `json:"name"`
		Description   *string `json:"description"`
		AvatarURL     *string `json:"avatar_url"`
		WebhookURL    string  `json:"webhook_url"`
		SigningSecret string  `json:"signing_secret"`
	} `json:"bot"`
}

type botDeliveryEventDTO struct {
	ID              string          `json:"id"`
	EventType       string          `json:"event_type"`
	Status          string          `json:"status"`
	RetryCount      int             `json:"retry_count"`
	ExecutionResult json.RawMessage `json:"execution_result"`
	DeliveredAt     *time.Time      `json:"delivered_at"`
	InsertedAt      time.Time       `json:"inserted_at"`
}

// GET /api/v1/servers/{server_id}/bots
func (h *BotManagerHandler) Index(w http.ResponseWriter, r *http.Request) {
	serverID, ok := h.requireServerManager(w, r)
	if !ok {
		return
	}

	items, err := h.listInstallations(r.Context(), serverID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	WriteOK(w, http.StatusOK, items)
}

// POST /api/v1/servers/{server_id}/bots
func (h *BotManagerHandler) Create(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	serverID, ok := h.requireServerManager(w, r)
	if !ok {
		return
	}

	var body struct {
		Name              string   `json:"name"`
		Description       *string  `json:"description"`
		WebhookURL        string   `json:"webhook_url"`
		AvatarURL         *string  `json:"avatar_url"`
		GrantedScopes     []string `json:"granted_scopes"`
		SubscribedEvents  []string `json:"subscribed_events"`
		AllowedChannelIDs []string `json:"allowed_channel_ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	name := strings.TrimSpace(body.Name)
	webhookURL := strings.TrimSpace(body.WebhookURL)
	if name == "" || len([]rune(name)) > 80 {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"name": {"is required"}})
		return
	}
	if _, err := netguard.ValidateURL(webhookURL, h.cfg.AllowPrivateWebhooks); err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"webhook_url": {"is invalid or unsafe"}})
		return
	}

	scopes := body.GrantedScopes
	if len(scopes) == 0 {
		scopes = []string{"channel.messages.send"}
	}
	allowedChannels := body.AllowedChannelIDs
	if allowedChannels == nil {
		allowedChannels = []string{}
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	now := time.Now().UTC()
	botUserID := uuid.NewString()
	botID := uuid.NewString()
	instID := uuid.NewString()
	botUsername := "bot_" + randomHex(6)
	signingSecret := "whsec_" + randomURLSafe(24)
	displayName := name + " [BOT]"

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO users (id, username, display_name, avatar, global_role, is_bot, confirmed_at, inserted_at, updated_at)
		VALUES ($1, $2, $3, $4, 'user', true, $5, $5, $5)
	`, botUserID, botUsername, displayName, body.AvatarURL, now); err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "bot_create_failed", nil)
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO server_members (id, server_id, user_id, role, permissions, joined_at, inserted_at, updated_at)
		VALUES ($1, $2, $3, 'member', $4, $5, $5, $5)
	`, uuid.NewString(), serverID, botUserID, domain.DefaultMemberPermissions, now); err != nil {
		WriteError(w, http.StatusInternalServerError, "bot_create_failed", nil)
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO bots (
			id, creator_id, bot_user_id, name, description, avatar_url, webhook_url, signing_secret,
			requested_scopes, status, inserted_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'active', $10, $10)
	`, botID, sess.User.ID, botUserID, name, body.Description, body.AvatarURL, webhookURL, signingSecret, scopes, now); err != nil {
		WriteError(w, http.StatusInternalServerError, "bot_create_failed", nil)
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO bot_installations (
			id, bot_id, server_id, installed_by_id, status,
			granted_scopes, allowed_channel_ids, inserted_at, updated_at
		)
		VALUES ($1, $2, $3, $4, 'enabled', $5, $6::uuid[], $7, $7)
	`, instID, botID, serverID, sess.User.ID, scopes, allowedChannels, now); err != nil {
		WriteError(w, http.StatusInternalServerError, "bot_create_failed", nil)
		return
	}

	for _, evType := range body.SubscribedEvents {
		_, _ = tx.Exec(r.Context(), `
			INSERT INTO bot_subscriptions (id, bot_installation_id, event_type, filter, is_enabled, inserted_at, updated_at)
			VALUES ($1, $2, $3, '{}'::jsonb, true, $4, $4)
			ON CONFLICT DO NOTHING
		`, uuid.NewString(), instID, evType, now)
	}

	rawToken, prefix, hash := generateBotToken()
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO bot_tokens (id, bot_id, bot_installation_id, token_prefix, token_hash, scopes, inserted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, uuid.NewString(), botID, instID, prefix, hash, scopes, now); err != nil {
		WriteError(w, http.StatusInternalServerError, "bot_create_failed", nil)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "bot_create_failed", nil)
		return
	}

	inst, err := h.getInstallation(r.Context(), serverID, instID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	WriteOK(w, http.StatusCreated, map[string]any{
		"installation": inst,
		"raw_token":    rawToken,
	})
}

// PATCH /api/v1/servers/{server_id}/bots/{installation_id}
func (h *BotManagerHandler) Update(w http.ResponseWriter, r *http.Request) {
	serverID, ok := h.requireServerManager(w, r)
	if !ok {
		return
	}
	instID, ok := ParseUUID(r.PathValue("installation_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return
	}

	cur, err := h.getInstallation(r.Context(), serverID, instID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "installation_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	var body struct {
		Status            *string  `json:"status"`
		WebhookURL        *string  `json:"webhook_url"`
		GrantedScopes     []string `json:"granted_scopes"`
		SubscribedEvents  []string `json:"subscribed_events"`
		AllowedChannelIDs []string `json:"allowed_channel_ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	status := cur.Status
	if body.Status != nil && (*body.Status == "enabled" || *body.Status == "disabled") {
		status = *body.Status
	}
	webhookURL := cur.Bot.WebhookURL
	if body.WebhookURL != nil {
		trimmed := strings.TrimSpace(*body.WebhookURL)
		if _, err := netguard.ValidateURL(trimmed, h.cfg.AllowPrivateWebhooks); err != nil {
			WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"webhook_url": {"is invalid or unsafe"}})
			return
		}
		webhookURL = trimmed
	}

	scopes := cur.GrantedScopes
	if body.GrantedScopes != nil {
		scopes = body.GrantedScopes
	}
	allowedChannels := cur.AllowedChannelIDs
	if body.AllowedChannelIDs != nil {
		allowedChannels = body.AllowedChannelIDs
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	if webhookURL != cur.Bot.WebhookURL {
		if _, err := tx.Exec(r.Context(), `UPDATE bots SET webhook_url = $2, updated_at = NOW() WHERE id = $1`, cur.Bot.ID, webhookURL); err != nil {
			WriteError(w, http.StatusInternalServerError, "config_update_failed", nil)
			return
		}
	}

	if _, err := tx.Exec(r.Context(), `
		UPDATE bot_installations
		SET status = $2, granted_scopes = $3, allowed_channel_ids = $4::uuid[], updated_at = NOW()
		WHERE id = $1 AND server_id = $5
	`, instID, status, scopes, allowedChannels, serverID); err != nil {
		WriteError(w, http.StatusInternalServerError, "config_update_failed", nil)
		return
	}

	if body.SubscribedEvents != nil {
		_, _ = tx.Exec(r.Context(), `DELETE FROM bot_subscriptions WHERE bot_installation_id = $1`, instID)
		now := time.Now().UTC()
		for _, evType := range body.SubscribedEvents {
			_, _ = tx.Exec(r.Context(), `
				INSERT INTO bot_subscriptions (id, bot_installation_id, event_type, filter, is_enabled, inserted_at, updated_at)
				VALUES ($1, $2, $3, '{}'::jsonb, true, $4, $4)
				ON CONFLICT DO NOTHING
			`, uuid.NewString(), instID, evType, now)
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "config_update_failed", nil)
		return
	}

	updated, err := h.getInstallation(r.Context(), serverID, instID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	WriteOK(w, http.StatusOK, updated)
}

// POST /api/v1/servers/{server_id}/bots/{installation_id}/rotate-token
func (h *BotManagerHandler) RotateToken(w http.ResponseWriter, r *http.Request) {
	serverID, ok := h.requireServerManager(w, r)
	if !ok {
		return
	}
	instID, ok := ParseUUID(r.PathValue("installation_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return
	}

	var botID string
	err := h.pool.QueryRow(r.Context(), `
		SELECT bot_id FROM bot_installations WHERE id = $1 AND server_id = $2
	`, instID, serverID).Scan(&botID)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "installation_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	_, _ = tx.Exec(r.Context(), `
		UPDATE bot_tokens SET revoked_at = NOW()
		WHERE bot_installation_id = $1 AND revoked_at IS NULL
	`, instID)

	var scopes []string
	_ = tx.QueryRow(r.Context(), `SELECT COALESCE(granted_scopes, '{}') FROM bot_installations WHERE id = $1`, instID).Scan(&scopes)

	rawToken, prefix, hash := generateBotToken()
	now := time.Now().UTC()
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO bot_tokens (id, bot_id, bot_installation_id, token_prefix, token_hash, scopes, inserted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, uuid.NewString(), botID, instID, prefix, hash, scopes, now); err != nil {
		WriteError(w, http.StatusInternalServerError, "rotate_failed", nil)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "rotate_failed", nil)
		return
	}

	WriteOK(w, http.StatusOK, map[string]string{
		"raw_token":    rawToken,
		"token_prefix": prefix,
	})
}

// DELETE /api/v1/servers/{server_id}/bots/{installation_id}
func (h *BotManagerHandler) Delete(w http.ResponseWriter, r *http.Request) {
	serverID, ok := h.requireServerManager(w, r)
	if !ok {
		return
	}
	instID, ok := ParseUUID(r.PathValue("installation_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		UPDATE bot_installations
		SET status = 'uninstalled', uninstalled_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND server_id = $2 AND uninstalled_at IS NULL
	`, instID, serverID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if tag.RowsAffected() == 0 {
		WriteError(w, http.StatusNotFound, "installation_not_found", nil)
		return
	}

	_, _ = h.pool.Exec(r.Context(), `
		UPDATE bot_tokens SET revoked_at = NOW()
		WHERE bot_installation_id = $1 AND revoked_at IS NULL
	`, instID)
	_, _ = h.pool.Exec(r.Context(), `
		UPDATE bot_subscriptions SET is_enabled = false, updated_at = NOW()
		WHERE bot_installation_id = $1
	`, instID)

	WriteOK(w, http.StatusOK, map[string]bool{"uninstalled": true})
}

// GET /api/v1/servers/{server_id}/bots/{installation_id}/deliveries?limit=30
func (h *BotManagerHandler) Deliveries(w http.ResponseWriter, r *http.Request) {
	serverID, ok := h.requireServerManager(w, r)
	if !ok {
		return
	}
	instID, ok := ParseUUID(r.PathValue("installation_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return
	}
	limit := ParseIntParam(r.URL.Query().Get("limit"), 30, 1, 100)

	rows, err := h.pool.Query(r.Context(), `
		SELECT id, event_type, status, retry_count, COALESCE(execution_result, '{}'::jsonb), delivered_at, inserted_at
		FROM bot_events
		WHERE server_id = $1 AND bot_installation_id = $2
		ORDER BY inserted_at DESC
		LIMIT $3
	`, serverID, instID, limit)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer rows.Close()

	events := make([]botDeliveryEventDTO, 0)
	for rows.Next() {
		var ev botDeliveryEventDTO
		if rows.Scan(&ev.ID, &ev.EventType, &ev.Status, &ev.RetryCount, &ev.ExecutionResult, &ev.DeliveredAt, &ev.InsertedAt) == nil {
			events = append(events, ev)
		}
	}
	WriteOK(w, http.StatusOK, events)
}

// POST /api/v1/servers/{server_id}/bots/deliveries/{event_id}/retry
func (h *BotManagerHandler) RetryDelivery(w http.ResponseWriter, r *http.Request) {
	serverID, ok := h.requireServerManager(w, r)
	if !ok {
		return
	}
	eventID, ok := ParseUUID(r.PathValue("event_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return
	}

	var ev botDeliveryEventDTO
	err := h.pool.QueryRow(r.Context(), `
		UPDATE bot_events
		SET status = 'pending', next_attempt_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND server_id = $2 AND status IN ('failed', 'dead')
		RETURNING id, event_type, status, retry_count, COALESCE(execution_result, '{}'::jsonb), delivered_at, inserted_at
	`, eventID, serverID).Scan(
		&ev.ID, &ev.EventType, &ev.Status, &ev.RetryCount, &ev.ExecutionResult, &ev.DeliveredAt, &ev.InsertedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusConflict, "not_retryable", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}

	h.worker.Wake()
	WriteOK(w, http.StatusOK, ev)
}

// POST /api/v1/messages/{message_id}/bot-actions/{action_key}
func (h *BotManagerHandler) TriggerBotAction(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)
	msgID, ok := ParseUUID(r.PathValue("message_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_message_id", nil)
		return
	}
	actionKey := strings.TrimSpace(r.PathValue("action_key"))
	if actionKey == "" {
		WriteError(w, http.StatusBadRequest, "invalid_action_key", nil)
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	defer tx.Rollback(r.Context())

	var channelID, serverID, authorUserID, memberRole string
	var perms int32
	var rawContent []byte
	var deletedAt *time.Time

	err = tx.QueryRow(r.Context(), `
		SELECT m.channel_id, c.server_id, m.user_id, COALESCE(m.content, '{}'::jsonb), m.deleted_at,
		       COALESCE(sm.role, 'member'), COALESCE(sm.permissions, 0)
		FROM messages m
		JOIN channels c ON c.id = m.channel_id
		LEFT JOIN server_members sm ON sm.server_id = c.server_id AND sm.user_id = $2
		WHERE m.id = $1
		FOR UPDATE OF m
	`, msgID, sess.User.ID).Scan(&channelID, &serverID, &authorUserID, &rawContent, &deletedAt, &memberRole, &perms)
	if errors.Is(err, pgx.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "message_not_found", nil)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	if !domain.HasPermission(perms, domain.PermViewChannel) || deletedAt != nil {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}

	var contentMap map[string]any
	if err := json.Unmarshal(rawContent, &contentMap); err != nil {
		WriteError(w, http.StatusUnprocessableEntity, "bot_action_failed", nil)
		return
	}
	if _, alreadyResolved := contentMap["action_resolution"]; alreadyResolved {
		WriteError(w, http.StatusConflict, "already_resolved", nil)
		return
	}

	rawActions, _ := contentMap["actions"].([]any)
	var matchedLabel string
	var matchedPayload any
	found := false
	for _, item := range rawActions {
		act, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if key, _ := act["action_key"].(string); key == actionKey {
			matchedLabel, _ = act["label"].(string)
			matchedPayload = act["payload"]
			found = true
			break
		}
	}
	if !found {
		WriteError(w, http.StatusUnprocessableEntity, "bot_action_failed", nil)
		return
	}

	resolvedAt := time.Now().UTC()
	resolution := map[string]any{
		"action_key":         actionKey,
		"label":              matchedLabel,
		"actor_id":           sess.User.ID,
		"actor_username":     sess.User.Username,
		"actor_display_name": sess.User.EffectiveDisplayName(),
		"actor_role":         memberRole,
		"resolved_at":        resolvedAt.Format(time.RFC3339Nano),
	}
	contentMap["action_resolution"] = resolution
	updatedContent, _ := json.Marshal(contentMap)

	if _, err := tx.Exec(r.Context(), `
		UPDATE messages SET content = $2, updated_at = NOW() WHERE id = $1
	`, msgID, updatedContent); err != nil {
		WriteError(w, http.StatusInternalServerError, "bot_action_failed", nil)
		return
	}

	var botID, installationID string
	_ = tx.QueryRow(r.Context(), `
		SELECT b.id, bi.id
		FROM bots b
		JOIN bot_installations bi ON bi.bot_id = b.id AND bi.server_id = $1 AND bi.status = 'enabled' AND bi.uninstalled_at IS NULL
		WHERE b.bot_user_id = $2
		LIMIT 1
	`, serverID, authorUserID).Scan(&botID, &installationID)

	interactionID := uuid.NewString()
	if installationID != "" {
		payloadBytes, _ := json.Marshal(matchedPayload)
		resolutionBytes, _ := json.Marshal(resolution)
		_, _ = tx.Exec(r.Context(), `
			INSERT INTO bot_interactions (
				id, bot_id, bot_installation_id, server_id, channel_id, message_id, created_by_user_id,
				action_key, label, payload, status, expires_at, responded_at, response_payload, inserted_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'responded', $11, $12, $13, $12, $12)
		`, interactionID, botID, installationID, serverID, channelID, msgID, sess.User.ID,
			actionKey, matchedLabel, payloadBytes, resolvedAt.Add(time.Hour), resolvedAt, resolutionBytes)
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "bot_action_failed", nil)
		return
	}

	dto, err := h.interactions.loadMessageDTO(r.Context(), msgID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "db_error", nil)
		return
	}
	h.hub.BroadcastEvent("channel:"+channelID, "message.updated", dto)

	if installationID != "" {
		metadata := contentMap["metadata"]
		_ = h.worker.DispatchToInstallation(r.Context(), serverID, installationID, channelID, "interaction.responded", map[string]any{
			"interaction_id": interactionID,
			"action_key":     actionKey,
			"label":          matchedLabel,
			"action_payload": matchedPayload,
			"metadata":       metadata,
			"actor": map[string]any{
				"id":           sess.User.ID,
				"username":     sess.User.Username,
				"display_name": sess.User.EffectiveDisplayName(),
				"global_role":  sess.User.GlobalRole,
				"member_role":  memberRole,
			},
			"message": map[string]any{
				"id":         msgID,
				"channel_id": channelID,
				"server_id":  serverID,
				"metadata":   metadata,
			},
		})
	}

	WriteOK(w, http.StatusOK, dto)
}

func (h *BotManagerHandler) requireServerManager(w http.ResponseWriter, r *http.Request) (string, bool) {
	sess := CurrentSession(r)
	serverID, ok := ParseUUID(r.PathValue("server_id"))
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_id", nil)
		return "", false
	}
	var mask int32
	err := h.pool.QueryRow(
		r.Context(),
		`SELECT permissions FROM server_members WHERE server_id = $1 AND user_id = $2`,
		serverID, sess.User.ID,
	).Scan(&mask)
	if err != nil || !domain.HasPermission(mask, domain.PermManageServer) {
		WriteError(w, http.StatusForbidden, "forbidden", nil)
		return "", false
	}
	return serverID, true
}

func (h *BotManagerHandler) listInstallations(ctx context.Context, serverID string) ([]botInstallationDTO, error) {
	rows, err := h.pool.Query(ctx, `
		SELECT bi.id, bi.server_id, bi.status, COALESCE(bi.granted_scopes, '{}'), COALESCE(bi.allowed_channel_ids::text[], '{}'),
		       b.id, b.name, b.description, b.avatar_url, b.webhook_url, b.signing_secret,
		       (SELECT bt.token_prefix FROM bot_tokens bt
		        WHERE bt.bot_installation_id = bi.id AND bt.revoked_at IS NULL
		        ORDER BY bt.inserted_at DESC LIMIT 1)
		FROM bot_installations bi
		JOIN bots b ON b.id = bi.bot_id
		WHERE bi.server_id = $1 AND bi.uninstalled_at IS NULL
		ORDER BY bi.inserted_at ASC
	`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]botInstallationDTO, 0)
	byID := make(map[string]int)
	ids := make([]string, 0)
	for rows.Next() {
		var item botInstallationDTO
		if err := rows.Scan(
			&item.ID, &item.ServerID, &item.Status, &item.GrantedScopes, &item.AllowedChannelIDs,
			&item.Bot.ID, &item.Bot.Name, &item.Bot.Description, &item.Bot.AvatarURL, &item.Bot.WebhookURL, &item.Bot.SigningSecret,
			&item.TokenPrefix,
		); err != nil {
			continue
		}
		item.SubscribedEvents = []string{}
		byID[item.ID] = len(out)
		ids = append(ids, item.ID)
		out = append(out, item)
	}

	if len(ids) > 0 {
		sRows, err := h.pool.Query(ctx, `
			SELECT bot_installation_id, event_type
			FROM bot_subscriptions
			WHERE bot_installation_id = ANY($1::uuid[]) AND is_enabled = true
		`, ids)
		if err == nil {
			defer sRows.Close()
			for sRows.Next() {
				var iid, ev string
				if sRows.Scan(&iid, &ev) == nil {
					if idx, ok := byID[iid]; ok {
						out[idx].SubscribedEvents = append(out[idx].SubscribedEvents, ev)
					}
				}
			}
		}
	}
	return out, nil
}

func (h *BotManagerHandler) getInstallation(ctx context.Context, serverID, instID string) (*botInstallationDTO, error) {
	items, err := h.listInstallations(ctx, serverID)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].ID == instID {
			return &items[i], nil
		}
	}
	return nil, pgx.ErrNoRows
}

func generateBotToken() (rawToken, prefix string, hash []byte) {
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	rawToken = botTokenPrefix + base64.RawURLEncoding.EncodeToString(buf)
	prefix = rawToken[:min(15, len(rawToken))]
	sum := sha256.Sum256([]byte(rawToken))
	hash = sum[:]
	return rawToken, prefix, hash
}

func randomURLSafe(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
