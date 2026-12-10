package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt-server/internal/auth"
	"xamt-server/internal/domain"
)

const (
	authTimeout      = 5 * time.Second
	maxFrameBytes    = 16 * 1024
	maxSubscriptions = 50
)

type Handler struct {
	pool           *pgxpool.Pool
	tokens         *auth.TokenStore
	hub            *Hub
	allowedOrigins []string
}

func NewHandler(pool *pgxpool.Pool, tokens *auth.TokenStore, hub *Hub, allowedOrigins []string) *Handler {
	return &Handler{
		pool:           pool,
		tokens:         tokens,
		hub:            hub,
		allowedOrigins: allowedOrigins,
	}
}

type incomingFrame struct {
	Op         string `json:"op"`
	Token      string `json:"token"`
	Topic      string `json:"topic"`
	ChannelID  string `json:"channel_id"`
	Active     bool   `json:"active"`
	MessageID  string `json:"message_id"`
	InsertedAt string `json:"inserted_at"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	opts := &websocket.AcceptOptions{}
	if len(h.allowedOrigins) > 0 {
		opts.OriginPatterns = h.allowedOrigins
	} else {
		// Dev fallback: allow proxied local origins; configure WS_ALLOWED_ORIGINS in prod
		opts.InsecureSkipVerify = true
	}

	conn, err := websocket.Accept(w, r, opts)
	if err != nil {
		return
	}
	conn.SetReadLimit(maxFrameBytes)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Step 1: First-frame authentication within 5 seconds
	authCtx, authCancel := context.WithTimeout(ctx, authTimeout)
	_, firstRaw, err := conn.Read(authCtx)
	authCancel()
	if err != nil {
		_ = conn.Close(4001, "auth_timeout")
		return
	}

	var first incomingFrame
	if err := json.Unmarshal(firstRaw, &first); err != nil || first.Op != "auth" {
		_ = conn.Close(4001, "unauthorized")
		return
	}

	sess, err := h.tokens.VerifyAPIToken(ctx, first.Token)
	if err != nil {
		_ = conn.Close(4001, "unauthorized")
		return
	}

	client := &Client{
		user:      sess.User,
		tokenHash: sess.TokenHash,
		send:      make(chan []byte, 64),
		servers:   make(map[string]struct{}),
		channels:  make(map[string]string),
		closeFn: func(code int, reason string) {
			_ = conn.Close(websocket.StatusCode(code), reason)
			cancel()
		},
	}

	h.hub.RegisterSession(client)
	defer h.hub.Unregister(client)

	// Start dedicated writer goroutine
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-client.send:
				if !ok {
					return
				}
				writeCtx, wCancel := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Write(writeCtx, websocket.MessageText, msg)
				wCancel()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()

	sendJSON(client, map[string]any{"op": "auth_ok", "user_id": client.user.ID})

	// Step 2: Frame read loop
	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}

		var frame incomingFrame
		if err := json.Unmarshal(raw, &frame); err != nil || frame.Op == "" {
			sendError(client, "invalid_json", "Expected JSON object with 'op'")
			continue
		}

		h.dispatchFrame(ctx, client, frame)
	}
}

func (h *Handler) dispatchFrame(ctx context.Context, client *Client, frame incomingFrame) {
	switch frame.Op {
	case "ping":
		sendJSON(client, map[string]any{"op": "pong"})

	case "auth":
		sendJSON(client, map[string]any{"op": "auth_ok", "user_id": client.user.ID})

	case "subscribe":
		h.handleSubscribe(ctx, client, frame.Topic)

	case "unsubscribe":
		h.handleUnsubscribe(client, frame.Topic)

	case "typing":
		client.mu.Lock()
		_, subscribed := client.channels[frame.ChannelID]
		client.mu.Unlock()
		if subscribed {
			h.hub.SetTyping(frame.ChannelID, client.user, frame.Active)
		}

	case "read_ack":
		client.mu.Lock()
		_, subscribed := client.channels[frame.ChannelID]
		client.mu.Unlock()
		if subscribed && isValidUUID(frame.MessageID) {
			go h.persistReadAck(client.user.ID, frame.ChannelID, frame.MessageID, frame.InsertedAt)
		}

	default:
		sendError(client, "unknown_op", "Unsupported op: "+frame.Op)
	}
}

func (h *Handler) handleSubscribe(ctx context.Context, client *Client, topic string) {
	client.mu.Lock()
	total := len(client.servers) + len(client.channels)
	client.mu.Unlock()
	if total >= maxSubscriptions {
		sendError(client, "limit_exceeded", "Too many subscriptions")
		return
	}

	switch {
	case strings.HasPrefix(topic, "server:"):
		serverID := strings.TrimPrefix(topic, "server:")
		if !isValidUUID(serverID) || !h.isServerMember(ctx, serverID, client.user.ID) {
			sendError(client, "forbidden", "Cannot subscribe to server")
			return
		}
		client.mu.Lock()
		client.servers[serverID] = struct{}{}
		client.mu.Unlock()
		h.hub.SubscribeServer(client, serverID)
		sendJSON(client, map[string]any{"op": "subscribed", "topic": topic})

	case strings.HasPrefix(topic, "channel:"):
		channelID := strings.TrimPrefix(topic, "channel:")
		if !isValidUUID(channelID) {
			sendError(client, "forbidden", "Cannot subscribe to channel")
			return
		}
		serverID, ok := h.canViewChannel(ctx, channelID, client.user.ID)
		if !ok {
			sendError(client, "forbidden", "Cannot subscribe to channel")
			return
		}

		client.mu.Lock()
		_, already := client.channels[channelID]
		client.channels[channelID] = serverID
		client.mu.Unlock()

		if already {
			sendJSON(client, map[string]any{"op": "subscribed", "topic": topic})
			return
		}

		online, typing := h.hub.SubscribeChannel(client, channelID)
		sendJSON(client, map[string]any{"op": "subscribed", "topic": topic})
		sendJSON(client, map[string]any{
			"op":    "event",
			"topic": topic,
			"type":  "presence.state",
			"data":  map[string]any{"online": online, "typing": typing},
		})

	default:
		sendError(client, "forbidden", "Unknown topic")
	}
}

func (h *Handler) handleUnsubscribe(client *Client, topic string) {
	switch {
	case strings.HasPrefix(topic, "server:"):
		serverID := strings.TrimPrefix(topic, "server:")
		client.mu.Lock()
		delete(client.servers, serverID)
		client.mu.Unlock()
		h.hub.UnsubscribeServer(client, serverID)
		sendJSON(client, map[string]any{"op": "unsubscribed", "topic": topic})

	case strings.HasPrefix(topic, "channel:"):
		channelID := strings.TrimPrefix(topic, "channel:")
		client.mu.Lock()
		delete(client.channels, channelID)
		client.mu.Unlock()
		h.hub.UnsubscribeChannel(client, channelID)
		sendJSON(client, map[string]any{"op": "unsubscribed", "topic": topic})
	}
}

func (h *Handler) isServerMember(ctx context.Context, serverID, userID string) bool {
	var exists bool
	_ = h.pool.QueryRow(
		ctx,
		`SELECT EXISTS(SELECT 1 FROM server_members WHERE server_id = $1 AND user_id = $2)`,
		serverID, userID,
	).Scan(&exists)
	return exists
}

func (h *Handler) canViewChannel(ctx context.Context, channelID, userID string) (string, bool) {
	var serverID string
	var perms int32
	err := h.pool.QueryRow(ctx, `
		SELECT c.server_id, sm.permissions
		FROM channels c
		JOIN server_members sm ON sm.server_id = c.server_id AND sm.user_id = $2
		WHERE c.id = $1
	`, channelID, userID).Scan(&serverID, &perms)
	if err != nil {
		return "", false
	}
	return serverID, domain.HasPermission(perms, domain.PermViewChannel)
}

func (h *Handler) persistReadAck(userID, channelID, messageID, insertedAtStr string) {
	ts, err := time.Parse(time.RFC3339Nano, insertedAtStr)
	if err != nil {
		ts = time.Now().UTC()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Advance read watermark monotonically so out-of-order acks never roll it back
	_, _ = h.pool.Exec(ctx, `
		INSERT INTO channel_reads (user_id, channel_id, last_read_message_id, last_read_at, inserted_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())
		ON CONFLICT (user_id, channel_id) DO UPDATE
		SET last_read_message_id = EXCLUDED.last_read_message_id,
		    last_read_at = EXCLUDED.last_read_at,
		    updated_at = NOW()
		WHERE channel_reads.last_read_at IS NULL OR EXCLUDED.last_read_at >= channel_reads.last_read_at
	`, userID, channelID, messageID, ts)
}

func sendJSON(client *Client, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	client.trySend(raw)
}

func sendError(client *Client, code, message string) {
	sendJSON(client, map[string]any{"op": "error", "code": code, "message": message})
}

func isValidUUID(id string) bool {
	_, err := uuid.Parse(id)
	return err == nil
}
