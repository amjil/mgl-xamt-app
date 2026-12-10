package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"xamt-server/internal/auth"
	"xamt-server/internal/bots"
	"xamt-server/internal/config"
	"xamt-server/internal/db"
	"xamt-server/internal/httpapi"
	"xamt-server/internal/preview"
	"xamt-server/internal/ws"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	tokenStore := auth.NewTokenStore(pool)
	hub := ws.NewHub()
	wsHandler := ws.NewHandler(pool, tokenStore, hub, cfg.AllowedWSOrigins)
	chatHandler := httpapi.NewChatHandler(pool, tokenStore, hub)
	oidcSvc := auth.NewMglOIDCService(cfg, pool, tokenStore)
	authHandler := httpapi.NewAuthHandler(pool, oidcSvc, hub)
	uploadHandler := httpapi.NewUploadHandler(cfg, pool, tokenStore)
	interactionHandler := httpapi.NewInteractionHandler(pool, hub)
	serverHandler := httpapi.NewServerHandler(pool, hub)
	discoveryHandler := httpapi.NewDiscoveryHandler(pool)
	userAdminHandler := httpapi.NewUserAdminHandler(pool)

	// Background bot webhook worker + link preview fetcher
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()

	botWorker := bots.NewWorker(pool, cfg.AllowPrivateWebhooks)
	botWorker.Start(workerCtx, 4)

	linkFetcher := preview.NewFetcher(pool, hub)
	chatHandler.SetIntegrations(botWorker, linkFetcher, interactionHandler)

	botManagerHandler := httpapi.NewBotManagerHandler(cfg, pool, hub, botWorker, interactionHandler)
	botAPIHandler := httpapi.NewBotAPIHandler(pool, hub)

	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		httpapi.WriteOK(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Raw WebSocket endpoint (first-frame auth)
	mux.Handle("GET /api/v1/ws", wsHandler)

	// Public Mgl ID OIDC endpoints
	mux.HandleFunc("POST /api/v1/auth/mgl/url", authHandler.MglURL)
	mux.HandleFunc("POST /api/v1/auth/mgl/callback", authHandler.MglCallback)
	// Browser OIDC landing (registered redirect_uri on Mgl ID) → SPA ?token= bridge
	mux.HandleFunc("GET /auth/mgl/callback", authHandler.MglBrowserCallback)

	// Media download (Bearer token or HMAC-SHA256 signed query URL)
	mux.HandleFunc("GET /uploads/{filename}", uploadHandler.Serve)

	// Authenticated client REST API (Go 1.22+ method+path routing)
	authed := func(h http.HandlerFunc) http.Handler {
		return httpapi.RequireAuth(tokenStore, h)
	}

	mux.Handle("GET /api/v1/me", authed(chatHandler.Me))
	mux.Handle("PATCH /api/v1/me/profile", authed(authHandler.UpdateProfile))
	mux.Handle("DELETE /api/v1/auth/session", authed(chatHandler.Logout))
	mux.Handle("DELETE /api/v1/auth/sessions", authed(chatHandler.LogoutAll))

	mux.Handle("GET /api/v1/servers", authed(chatHandler.ListServers))
	mux.Handle("GET /api/v1/servers/discover", authed(serverHandler.Discover))
	mux.Handle("POST /api/v1/servers", authed(serverHandler.CreateServer))
	mux.Handle("PATCH /api/v1/servers/{server_id}", authed(serverHandler.UpdateServer))
	mux.Handle("POST /api/v1/servers/{server_id}/join", authed(serverHandler.JoinServer))
	mux.Handle("GET /api/v1/servers/{server_id}/members", authed(serverHandler.ListMembers))
	mux.Handle("PATCH /api/v1/servers/{server_id}/members/{user_id}/role", authed(serverHandler.ChangeMemberRole))
	mux.Handle("DELETE /api/v1/servers/{server_id}/members/{user_id}", authed(serverHandler.KickMember))

	mux.Handle("GET /api/v1/servers/{server_id}/channels", authed(chatHandler.ListChannels))
	mux.Handle("POST /api/v1/servers/{server_id}/channels", authed(serverHandler.CreateChannel))
	mux.Handle("PATCH /api/v1/channels/{channel_id}", authed(serverHandler.UpdateChannel))
	mux.Handle("DELETE /api/v1/channels/{channel_id}", authed(serverHandler.DeleteChannel))
	mux.Handle("POST /api/v1/channels/{channel_id}/move", authed(serverHandler.MoveChannel))

	mux.Handle("GET /api/v1/servers/{server_id}/invites", authed(serverHandler.ListInvites))
	mux.Handle("POST /api/v1/servers/{server_id}/invites", authed(serverHandler.CreateInvite))
	mux.Handle("DELETE /api/v1/servers/{server_id}/invites/{invite_id}", authed(serverHandler.DeleteInvite))
	mux.Handle("GET /api/v1/invites/{code}", authed(serverHandler.ShowInvite))
	mux.Handle("POST /api/v1/invites/{code}/redeem", authed(serverHandler.RedeemInvite))

	mux.Handle("GET /api/v1/channels/{channel_id}/messages", authed(chatHandler.ListMessages))
	mux.Handle("POST /api/v1/channels/{channel_id}/messages", authed(chatHandler.CreateMessage))
	mux.Handle("GET /api/v1/channels/{channel_id}/pinned", authed(discoveryHandler.Pinned))

	mux.Handle("POST /api/v1/uploads", authed(uploadHandler.Create))

	mux.Handle("PATCH /api/v1/messages/{message_id}", authed(interactionHandler.UpdateMessage))
	mux.Handle("DELETE /api/v1/messages/{message_id}", authed(interactionHandler.DeleteMessage))
	mux.Handle("POST /api/v1/messages/{message_id}/reactions", authed(interactionHandler.ToggleReaction))
	mux.Handle("POST /api/v1/messages/{message_id}/pin", authed(interactionHandler.TogglePin))
	mux.Handle("POST /api/v1/messages/{message_id}/bookmark", authed(interactionHandler.ToggleBookmark))

	mux.Handle("POST /api/v1/channels/{channel_id}/polls", authed(interactionHandler.CreatePoll))
	mux.Handle("POST /api/v1/polls/{poll_id}/vote", authed(interactionHandler.VotePoll))
	mux.Handle("GET /api/v1/polls/{poll_id}/details", authed(interactionHandler.PollDetails))

	mux.Handle("GET /api/v1/search/messages", authed(discoveryHandler.SearchMessages))
	mux.Handle("GET /api/v1/bookmarks", authed(discoveryHandler.Bookmarks))

	mux.Handle("GET /api/v1/users/{username}", authed(userAdminHandler.ShowProfile))
	mux.Handle("GET /api/v1/admin/users", authed(userAdminHandler.AdminListUsers))
	mux.Handle("GET /api/v1/admin/users/{id}", authed(userAdminHandler.AdminShowUser))
	mux.Handle("PATCH /api/v1/admin/users/{id}", authed(userAdminHandler.AdminUpdateUser))

	// Bot Manager REST API (server managers)
	mux.Handle("GET /api/v1/servers/{server_id}/bots", authed(botManagerHandler.Index))
	mux.Handle("POST /api/v1/servers/{server_id}/bots", authed(botManagerHandler.Create))
	mux.Handle("PATCH /api/v1/servers/{server_id}/bots/{installation_id}", authed(botManagerHandler.Update))
	mux.Handle("POST /api/v1/servers/{server_id}/bots/{installation_id}/rotate-token", authed(botManagerHandler.RotateToken))
	mux.Handle("DELETE /api/v1/servers/{server_id}/bots/{installation_id}", authed(botManagerHandler.Delete))
	mux.Handle("GET /api/v1/servers/{server_id}/bots/{installation_id}/deliveries", authed(botManagerHandler.Deliveries))
	mux.Handle("POST /api/v1/servers/{server_id}/bots/deliveries/{event_id}/retry", authed(botManagerHandler.RetryDelivery))

	// Interactive message actions (Nomio review approve/reject)
	mux.Handle("POST /api/v1/messages/{message_id}/bot-actions/{action_key}", authed(botManagerHandler.TriggerBotAction))

	// External Bot API (Authorization: Bearer xamt_bot_...)
	mux.Handle("GET /api/v1/bot/me", botAPIHandler.RequireBotAuth(botAPIHandler.Me))
	mux.Handle("POST /api/v1/bot/channels/{channel_id}/messages", botAPIHandler.RequireBotAuth(botAPIHandler.SendMessage))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("xamt-server (Go) listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)

	workerCancel()
	botWorker.Wait()
	log.Println("xamt-server stopped cleanly")
}
