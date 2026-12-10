package bots

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt-server/internal/netguard"
)

const (
	maxRetryAttempts    = 5
	webhookTimeout      = 10 * time.Second
	maxResponseSnippet  = 512
	defaultWorkerCount  = 4
	pollFallbackSeconds = 2
)

// Event scopes aligned with Xamt.Bots.Permissions
var eventScopes = map[string]string{
	"member.joined":         "server.members.events",
	"member.left":           "server.members.events",
	"message.created":       "channel.messages.read",
	"message.updated":       "channel.messages.read",
	"message.deleted":       "channel.messages.read",
	"reaction.added":        "channel.messages.read",
	"bot.mentioned":         "channel.messages.read",
	"interaction.created":   "channel.messages.read",
	"interaction.responded": "channel.messages.read",
	"channel.created":       "channel.messages.read",
}

type Worker struct {
	pool         *pgxpool.Pool
	httpClient   *http.Client
	allowPrivate bool
	notifyCh     chan struct{}
	wg           sync.WaitGroup
}

func NewWorker(pool *pgxpool.Pool, allowPrivate bool) *Worker {
	return &Worker{
		pool:         pool,
		httpClient:   netguard.NewSafeClient(webhookTimeout, allowPrivate),
		allowPrivate: allowPrivate,
		notifyCh:     make(chan struct{}, 16),
	}
}

// Start launches background delivery goroutines until ctx is canceled.
func (w *Worker) Start(ctx context.Context, concurrency int) {
	if concurrency <= 0 {
		concurrency = defaultWorkerCount
	}
	for i := 0; i < concurrency; i++ {
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			w.loop(ctx)
		}()
	}
}

func (w *Worker) Wait() {
	w.wg.Wait()
}

// Wake nudges idle workers immediately after inserting or retrying a bot event.
func (w *Worker) Wake() {
	select {
	case w.notifyCh <- struct{}{}:
	default:
	}
}

// DispatchServerEvent enqueues webhook deliveries for enabled installations
// subscribed to eventType (and allowed for channelID when non-empty).
func (w *Worker) DispatchServerEvent(
	ctx context.Context,
	serverID string,
	channelID string,
	eventType string,
	payload map[string]any,
) error {
	requiredScope, ok := eventScopes[eventType]
	if !ok {
		return nil
	}

	rows, err := w.pool.Query(ctx, `
		SELECT bi.id, bi.bot_id, COALESCE(bi.allowed_channel_ids::text[], '{}')
		FROM bot_installations bi
		JOIN bot_subscriptions bs ON bs.bot_installation_id = bi.id
		JOIN bots b ON b.id = bi.bot_id
		WHERE bi.server_id = $1
		  AND bi.status = 'enabled'
		  AND bi.uninstalled_at IS NULL
		  AND b.status = 'active'
		  AND bs.event_type = $2
		  AND bs.is_enabled = true
		  AND $3 = ANY(bi.granted_scopes)
	`, serverID, eventType, requiredScope)
	if err != nil {
		return err
	}
	defer rows.Close()

	type target struct {
		instID  string
		botID   string
		allowed []string
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.instID, &t.botID, &t.allowed); err != nil {
			continue
		}
		if channelID != "" && len(t.allowed) > 0 && !containsStr(t.allowed, channelID) {
			continue
		}
		targets = append(targets, t)
	}
	if len(targets) == 0 {
		return nil
	}

	now := time.Now().UTC()
	for _, t := range targets {
		eventID := uuid.NewString()
		enriched := map[string]any{}
		for k, v := range payload {
			enriched[k] = v
		}
		enriched["id"] = eventID
		enriched["type"] = eventType
		enriched["event_id"] = eventID
		enriched["event_type"] = eventType
		enriched["version"] = 1
		enriched["created_at"] = now.Format(time.RFC3339Nano)
		enriched["timestamp"] = now.Format(time.RFC3339Nano)
		enriched["server_id"] = serverID
		if channelID != "" {
			enriched["channel_id"] = channelID
		}
		payloadBytes, err := json.Marshal(enriched)
		if err != nil {
			continue
		}

		var chID any
		if channelID != "" {
			chID = channelID
		}
		_, err = w.pool.Exec(ctx, `
			INSERT INTO bot_events (
				id, bot_id, bot_installation_id, server_id, channel_id, event_type, payload,
				status, retry_count, max_retries, next_attempt_at, execution_result, inserted_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending', 0, 5, $8, '{}'::jsonb, $8, $8)
		`, eventID, t.botID, t.instID, serverID, chID, eventType, payloadBytes, now)
		if err != nil {
			log.Printf("bots: failed to enqueue %s for installation %s: %v", eventType, t.instID, err)
		}
	}

	w.Wake()
	return nil
}

// DispatchToInstallation enqueues a targeted event (e.g. interaction.responded).
func (w *Worker) DispatchToInstallation(
	ctx context.Context,
	serverID, installationID, channelID, eventType string,
	payload map[string]any,
) error {
	var botID string
	err := w.pool.QueryRow(ctx, `
		SELECT bi.bot_id
		FROM bot_installations bi
		JOIN bots b ON b.id = bi.bot_id
		WHERE bi.id = $1 AND bi.server_id = $2 AND bi.status = 'enabled' AND bi.uninstalled_at IS NULL AND b.status = 'active'
	`, installationID, serverID).Scan(&botID)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	eventID := uuid.NewString()
	enriched := map[string]any{}
	for k, v := range payload {
		enriched[k] = v
	}
	enriched["id"] = eventID
	enriched["type"] = eventType
	enriched["event_id"] = eventID
	enriched["event_type"] = eventType
	enriched["version"] = 1
	enriched["created_at"] = now.Format(time.RFC3339Nano)
	enriched["timestamp"] = now.Format(time.RFC3339Nano)
	enriched["server_id"] = serverID
	if channelID != "" {
		enriched["channel_id"] = channelID
	}
	payloadBytes, err := json.Marshal(enriched)
	if err != nil {
		return err
	}

	var chID any
	if channelID != "" {
		chID = channelID
	}
	_, err = w.pool.Exec(ctx, `
		INSERT INTO bot_events (
			id, bot_id, bot_installation_id, server_id, channel_id, event_type, payload,
			status, retry_count, max_retries, next_attempt_at, execution_result, inserted_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending', 0, 5, $8, '{}'::jsonb, $8, $8)
	`, eventID, botID, installationID, serverID, chID, eventType, payloadBytes, now)
	if err != nil {
		return err
	}
	w.Wake()
	return nil
}

type claimedEvent struct {
	ID            string
	EventType     string
	Payload       json.RawMessage
	RetryCount    int
	MaxRetries    int
	WebhookURL    string
	SigningSecret string
}

func (w *Worker) loop(ctx context.Context) {
	ticker := time.NewTicker(pollFallbackSeconds * time.Second)
	defer ticker.Stop()

	for {
		for {
			ev, err := w.claimNext(ctx)
			if err != nil {
				if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
					log.Printf("bots: claim error: %v", err)
				}
				break
			}
			w.deliver(ctx, ev)
		}

		select {
		case <-ctx.Done():
			return
		case <-w.notifyCh:
		case <-ticker.C:
		}
	}
}

func (w *Worker) claimNext(ctx context.Context) (*claimedEvent, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var ev claimedEvent
	err = tx.QueryRow(ctx, `
		SELECT e.id, e.event_type, e.payload, e.retry_count, e.max_retries,
		       b.webhook_url, b.signing_secret
		FROM bot_events e
		JOIN bot_installations bi ON bi.id = e.bot_installation_id
		JOIN bots b ON b.id = e.bot_id
		WHERE bi.status = 'enabled'
		  AND bi.uninstalled_at IS NULL
		  AND b.status = 'active'
		  AND (
		      e.status = 'pending'
		      OR (e.status = 'failed' AND e.next_attempt_at <= NOW())
		  )
		ORDER BY e.next_attempt_at ASC, e.inserted_at ASC
		LIMIT 1
		FOR UPDATE OF e SKIP LOCKED
	`).Scan(&ev.ID, &ev.EventType, &ev.Payload, &ev.RetryCount, &ev.MaxRetries, &ev.WebhookURL, &ev.SigningSecret)
	if err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE bot_events SET status = 'processing', updated_at = NOW() WHERE id = $1
	`, ev.ID); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &ev, nil
}

func (w *Worker) deliver(ctx context.Context, ev *claimedEvent) {
	start := time.Now()
	result := map[string]any{}

	if _, err := netguard.ValidateURL(ev.WebhookURL, w.allowPrivate); err != nil {
		result["error"] = "unsafe webhook url"
		w.recordFailure(ctx, ev, result, true)
		return
	}

	// Elixir DeliveryWorker posts and signs event.payload directly
	body := []byte(ev.Payload)
	if !json.Valid(body) {
		body = []byte("{}")
	}

	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := SignPayload(ev.SigningSecret, ts, body)

	reqCtx, cancel := context.WithTimeout(ctx, webhookTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, ev.WebhookURL, bytes.NewReader(body))
	if err != nil {
		result["error"] = err.Error()
		w.recordFailure(ctx, ev, result, true)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Xamt-Bot-Webhook/1.0")
	req.Header.Set("X-Xamt-Event", ev.EventType)
	req.Header.Set("X-Xamt-Delivery", ev.ID)
	req.Header.Set("X-Xamt-Timestamp", ts)
	req.Header.Set("X-Xamt-Signature-256", "sha256="+sig)

	resp, err := w.httpClient.Do(req)
	result["duration_ms"] = time.Since(start).Milliseconds()

	if err != nil {
		result["error"] = err.Error()
		w.recordFailure(ctx, ev, result, false)
		return
	}
	defer resp.Body.Close()

	snippetBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseSnippet))
	result["http_status"] = resp.StatusCode
	if len(snippetBytes) > 0 {
		result["response_snippet"] = string(snippetBytes)
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		resJSON, _ := json.Marshal(result)
		_, _ = w.pool.Exec(ctx, `
			UPDATE bot_events
			SET status = 'delivered',
			    delivered_at = NOW(),
			    execution_result = $2,
			    updated_at = NOW()
			WHERE id = $1
		`, ev.ID, resJSON)
		return
	}

	w.recordFailure(ctx, ev, result, false)
}

func (w *Worker) recordFailure(ctx context.Context, ev *claimedEvent, result map[string]any, fatal bool) {
	nextRetryCount := ev.RetryCount + 1
	status := "failed"
	maxRetries := ev.MaxRetries
	if maxRetries <= 0 {
		maxRetries = maxRetryAttempts
	}
	var nextAttemptAt time.Time
	now := time.Now().UTC()

	if fatal || nextRetryCount >= maxRetries {
		status = "dead"
		nextAttemptAt = now
	} else {
		// Match Oban DeliveryWorker backoff: 2^(attempt-1)*15 seconds
		backoffSec := int64(1<<(nextRetryCount-1)) * 15
		nextAttemptAt = now.Add(time.Duration(backoffSec) * time.Second)
	}

	resJSON, _ := json.Marshal(result)
	_, _ = w.pool.Exec(ctx, `
		UPDATE bot_events
		SET status = $2,
		    retry_count = $3,
		    next_attempt_at = $4,
		    execution_result = $5,
		    updated_at = NOW()
		WHERE id = $1
	`, ev.ID, status, nextRetryCount, nextAttemptAt, resJSON)
}

// SignPayload produces hex HMAC-SHA256 over "<timestamp>.<body>" matching xamt-bot verification.
func SignPayload(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
