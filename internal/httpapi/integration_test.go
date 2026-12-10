package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt-server/internal/auth"
	"xamt-server/internal/bots"
	"xamt-server/internal/config"
	"xamt-server/internal/domain"
	"xamt-server/internal/httpapi"
	"xamt-server/internal/ws"
)

type testFixtures struct {
	pool           *pgxpool.Pool
	userID         string
	username       string
	botUserID      string
	botID          string
	serverID       string
	channelID      string
	installationID string
	signingSecret  string
}

func openTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dbURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("ping test db: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func seedFixtures(t *testing.T, pool *pgxpool.Pool, webhookURL string) *testFixtures {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	suffix := uuid.NewString()[:8]

	f := &testFixtures{
		pool:           pool,
		userID:         uuid.NewString(),
		username:       "it_user_" + suffix,
		botUserID:      uuid.NewString(),
		botID:          uuid.NewString(),
		serverID:       uuid.NewString(),
		channelID:      uuid.NewString(),
		installationID: uuid.NewString(),
		signingSecret:  "whsec_integration_" + suffix,
	}

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed failed (%s): %v", query, err)
		}
	}

	exec(`INSERT INTO users (id, username, display_name, global_role, is_bot, inserted_at, updated_at)
	      VALUES ($1, $2, $3, 'admin', false, $4, $4)`,
		f.userID, f.username, "Reviewer "+suffix, now)

	exec(`INSERT INTO users (id, username, display_name, global_role, is_bot, inserted_at, updated_at)
	      VALUES ($1, $2, 'Nomio Bot', 'user', true, $3, $3)`,
		f.botUserID, "bot_it_"+suffix, now)

	exec(`INSERT INTO servers (id, name, slug, visibility, owner_id, inserted_at, updated_at)
	      VALUES ($1, $2, $3, 'private', $4, $5, $5)`,
		f.serverID, "Review Hall "+suffix, "review-hall-"+suffix, f.userID, now)

	exec(`INSERT INTO server_members (id, server_id, user_id, role, permissions, joined_at, inserted_at, updated_at)
	      VALUES ($1, $2, $3, 'owner', $4, $5, $5, $5)`,
		uuid.NewString(), f.serverID, f.userID, domain.DefaultAdminPermissions, now)

	exec(`INSERT INTO server_members (id, server_id, user_id, role, permissions, joined_at, inserted_at, updated_at)
	      VALUES ($1, $2, $3, 'member', $4, $5, $5, $5)`,
		uuid.NewString(), f.serverID, f.botUserID, domain.DefaultMemberPermissions, now)

	exec(`INSERT INTO channels (id, server_id, name, slug, type, position, inserted_at, updated_at)
	      VALUES ($1, $2, 'article-review', 'article-review', 'text', 0, $3, $3)`,
		f.channelID, f.serverID, now)

	exec(`INSERT INTO bots (
	        id, creator_id, bot_user_id, name, webhook_url, signing_secret,
	        requested_scopes, status, inserted_at, updated_at
	      )
	      VALUES ($1, $2, $3, 'Nomio Reviewer', $4, $5, $6, 'active', $7, $7)`,
		f.botID, f.userID, f.botUserID, webhookURL, f.signingSecret,
		[]string{"channel.messages.send", "channel.messages.read"}, now)

	exec(`INSERT INTO bot_installations (
	        id, bot_id, server_id, installed_by_id, status,
	        granted_scopes, allowed_channel_ids, inserted_at, updated_at
	      )
	      VALUES ($1, $2, $3, $4, 'enabled', $5, $6::uuid[], $7, $7)`,
		f.installationID, f.botID, f.serverID, f.userID,
		[]string{"channel.messages.send", "channel.messages.read"},
		[]string{f.channelID}, now)

	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM bot_events WHERE server_id = $1`, f.serverID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM bot_interactions WHERE server_id = $1`, f.serverID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM bot_tokens WHERE bot_installation_id = $1`, f.installationID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM bot_subscriptions WHERE bot_installation_id = $1`, f.installationID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM bot_installations WHERE id = $1`, f.installationID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM bots WHERE id = $1`, f.botID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM messages WHERE channel_id = $1`, f.channelID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM channels WHERE id = $1`, f.channelID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM server_members WHERE server_id = $1`, f.serverID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM servers WHERE id = $1`, f.serverID)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM users_tokens WHERE user_id = ANY($1::uuid[])`, []string{f.userID, f.botUserID})
		_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, []string{f.userID, f.botUserID})
	})

	return f
}

func newTestServer(
	t *testing.T,
	pool *pgxpool.Pool,
	worker *bots.Worker,
) (*httptest.Server, *auth.TokenStore, *ws.Hub) {
	t.Helper()

	cfg := &config.Config{AllowPrivateWebhooks: true}
	tokenStore := auth.NewTokenStore(pool)
	hub := ws.NewHub()
	wsHandler := ws.NewHandler(pool, tokenStore, hub, nil)
	chatHandler := httpapi.NewChatHandler(pool, tokenStore, hub)
	interactionHandler := httpapi.NewInteractionHandler(pool, hub)
	botManagerHandler := httpapi.NewBotManagerHandler(cfg, pool, hub, worker, interactionHandler)

	mux := http.NewServeMux()
	authed := func(h http.HandlerFunc) http.Handler {
		return httpapi.RequireAuth(tokenStore, h)
	}

	mux.Handle("GET /api/v1/ws", wsHandler)
	mux.Handle("GET /api/v1/me", authed(chatHandler.Me))
	mux.Handle("DELETE /api/v1/auth/session", authed(chatHandler.Logout))
	mux.Handle("POST /api/v1/messages/{message_id}/bot-actions/{action_key}", authed(botManagerHandler.TriggerBotAction))

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, tokenStore, hub
}

func drainWS(t *testing.T, ctx context.Context, conn *websocket.Conn, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if _, _, err := conn.Read(ctx); err != nil {
			t.Fatalf("ws drain read %d: %v", i, err)
		}
	}
}

func TestAuthAndWebSocketFlow(t *testing.T) {
	pool := openTestDB(t)
	fix := seedFixtures(t, pool, "https://example.invalid/webhook")
	worker := bots.NewWorker(pool, true)
	srv, tokenStore, _ := newTestServer(t, pool, worker)

	// 1. Unauthenticated /me must return 401
	resp, err := http.Get(srv.URL + "/api/v1/me")
	if err != nil {
		t.Fatalf("GET /me: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	// 2. Issue real API token and verify /me returns 200
	token, err := tokenStore.IssueAPIToken(context.Background(), fix.userID)
	if err != nil {
		t.Fatalf("IssueAPIToken: %v", err)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /me authed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with Bearer token, got %d", resp.StatusCode)
	}

	// 3. Connect WebSocket, authenticate in first frame, and subscribe to channel
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer conn.CloseNow()

	authFrame, _ := json.Marshal(map[string]string{"op": "auth", "token": token})
	if err := conn.Write(ctx, websocket.MessageText, authFrame); err != nil {
		t.Fatalf("ws write auth: %v", err)
	}

	_, raw, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("ws read auth_ok: %v", err)
	}
	if !strings.Contains(string(raw), `"op":"auth_ok"`) {
		t.Fatalf("expected auth_ok frame, got %s", string(raw))
	}

	subFrame, _ := json.Marshal(map[string]string{"op": "subscribe", "topic": "channel:" + fix.channelID})
	if err := conn.Write(ctx, websocket.MessageText, subFrame); err != nil {
		t.Fatalf("ws write subscribe: %v", err)
	}
	// presence.diff (self join) + subscribed + presence.state
	drainWS(t, ctx, conn, 3)

	// 4. Logout via REST must disconnect the active WebSocket with status 4003
	delReq, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/auth/session", nil)
	delReq.Header.Set("Authorization", "Bearer "+token)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("DELETE /auth/session: %v", err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", delResp.StatusCode)
	}

	_, _, err = conn.Read(ctx)
	if websocket.CloseStatus(err) != 4003 {
		t.Fatalf("expected WS close status 4003 (session_revoked), got status=%d err=%v", websocket.CloseStatus(err), err)
	}

	// 5. Revoked token must fail on subsequent REST call
	req2, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/me", nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("GET /me after logout: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", resp2.StatusCode)
	}
}

func TestTriggerBotActionConcurrencyAndDelivery(t *testing.T) {
	pool := openTestDB(t)

	type webhookCapture struct {
		eventHeader string
		timestamp   string
		signature   string
		body        []byte
	}
	capturedCh := make(chan webhookCapture, 4)

	var expectedSecret atomic.Value
	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		capturedCh <- webhookCapture{
			eventHeader: r.Header.Get("X-Xamt-Event"),
			timestamp:   r.Header.Get("X-Xamt-Timestamp"),
			signature:   r.Header.Get("X-Xamt-Signature-256"),
			body:        body,
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(webhookSrv.Close)

	fix := seedFixtures(t, pool, webhookSrv.URL+"/webhooks/xamt")
	expectedSecret.Store(fix.signingSecret)

	workerCtx, workerCancel := context.WithCancel(context.Background())
	worker := bots.NewWorker(pool, true)
	worker.Start(workerCtx, 2)
	t.Cleanup(func() {
		workerCancel()
		worker.Wait()
	})

	srv, tokenStore, _ := newTestServer(t, pool, worker)
	token, err := tokenStore.IssueAPIToken(context.Background(), fix.userID)
	if err != nil {
		t.Fatalf("IssueAPIToken: %v", err)
	}

	msgID := uuid.NewString()
	now := time.Now().UTC()
	contentJSON := `{
		"type": "rich_text",
		"metadata": {"article_id": "1042"},
		"actions": [
			{"action_key": "approve_article", "label": "Approve", "style": "primary", "payload": {"article_id": "1042"}},
			{"action_key": "reject_article", "label": "Reject", "style": "danger", "payload": {"article_id": "1042"}}
		]
	}`
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO messages (id, channel_id, user_id, content, content_type, content_html, search_text, is_pinned, inserted_at, updated_at)
		VALUES ($1, $2, $3, $4::jsonb, 'rich_text', '<p>Pending article #1042</p>', 'pending article #1042', false, $5, $5)
	`, msgID, fix.channelID, fix.botUserID, contentJSON, now); err != nil {
		t.Fatalf("insert interactive message: %v", err)
	}

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws"
	wsCtx, wsCancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer wsCancel()

	conn, _, err := websocket.Dial(wsCtx, wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer conn.CloseNow()

	authFrame, _ := json.Marshal(map[string]string{"op": "auth", "token": token})
	_ = conn.Write(wsCtx, websocket.MessageText, authFrame)
	_, _, _ = conn.Read(wsCtx) // auth_ok

	subFrame, _ := json.Marshal(map[string]string{"op": "subscribe", "topic": "channel:" + fix.channelID})
	_ = conn.Write(wsCtx, websocket.MessageText, subFrame)
	drainWS(t, wsCtx, conn, 3) // presence.diff + subscribed + presence.state

	const racers = 5
	start := make(chan struct{})
	var okCount atomic.Int32
	var conflictCount atomic.Int32
	var wg sync.WaitGroup

	actionURL := srv.URL + "/api/v1/messages/" + msgID + "/bot-actions/approve_article"
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			req, _ := http.NewRequest(http.MethodPost, actionURL, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Errorf("POST bot-action error: %v", err)
				return
			}
			defer resp.Body.Close()

			switch resp.StatusCode {
			case http.StatusOK:
				okCount.Add(1)
			case http.StatusConflict:
				conflictCount.Add(1)
			default:
				body, _ := io.ReadAll(resp.Body)
				t.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
			}
		}()
	}

	close(start)
	wg.Wait()

	if okCount.Load() != 1 || conflictCount.Load() != racers-1 {
		t.Fatalf("expected 1x 200 OK and %dx 409 Conflict, got ok=%d conflict=%d",
			racers-1, okCount.Load(), conflictCount.Load())
	}

	// Assert WebSocket received message.updated containing action_resolution
	foundUpdated := false
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		readCtx, cancel := context.WithTimeout(wsCtx, 500*time.Millisecond)
		_, wsRaw, err := conn.Read(readCtx)
		cancel()
		if err != nil {
			continue
		}
		if strings.Contains(string(wsRaw), `"type":"message.updated"`) &&
			strings.Contains(string(wsRaw), `"action_key":"approve_article"`) {
			foundUpdated = true
			break
		}
	}
	if !foundUpdated {
		t.Fatal("expected message.updated with approve_article over WS")
	}

	// Assert webhook worker delivered interaction.responded with a valid HMAC signature
	select {
	case cap := <-capturedCh:
		if cap.eventHeader != "interaction.responded" {
			t.Fatalf("expected X-Xamt-Event=interaction.responded, got %q", cap.eventHeader)
		}
		wantSig := "sha256=" + bots.SignPayload(expectedSecret.Load().(string), cap.timestamp, cap.body)
		if cap.signature != wantSig {
			t.Fatalf("invalid webhook HMAC signature: got %q, want %q", cap.signature, wantSig)
		}
		if !strings.Contains(string(cap.body), `"article_id":"1042"`) {
			t.Fatalf("expected article_id metadata in webhook payload, got %s", string(cap.body))
		}
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for interaction.responded webhook delivery")
	}

	// Assert exactly 1 bot_events row exists and reached 'delivered' status
	deadline = time.Now().Add(2 * time.Second)
	for {
		var count int
		var status string
		err := pool.QueryRow(context.Background(), `
			SELECT COUNT(*), COALESCE(MAX(status), '')
			FROM bot_events
			WHERE server_id = $1 AND bot_installation_id = $2 AND event_type = 'interaction.responded'
		`, fix.serverID, fix.installationID).Scan(&count, &status)
		if err != nil {
			t.Fatalf("query bot_events: %v", err)
		}
		if count == 1 && status == "delivered" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected 1 delivered bot_event, got count=%d status=%q", count, status)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
