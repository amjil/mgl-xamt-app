package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt/internal/auth"
	"xamt/internal/channel"
	"xamt/internal/events"
	"xamt/internal/pushclient"
	"xamt/internal/server"
)

const maxJSONBodyBytes = 64 << 10

type Server struct {
	db         *pgxpool.Pool
	oauthH     *auth.OAuthHandler
	verifier   *auth.Verifier
	serverSvc  *server.Service
	channelSvc *channel.Service
	routesCfg  *events.RoutesFile
	pushCli    *pushclient.Client
}

func NewRouter(
	db *pgxpool.Pool,
	oauthH *auth.OAuthHandler,
	verifier *auth.Verifier,
	serverSvc *server.Service,
	channelSvc *channel.Service,
	routesCfg *events.RoutesFile,
	pushCli *pushclient.Client,
	allowedOrigins []string,
) http.Handler {
	s := &Server{
		db:         db,
		oauthH:     oauthH,
		verifier:   verifier,
		serverSvc:  serverSvc,
		channelSvc: channelSvc,
		routesCfg:  routesCfg,
		pushCli:    pushCli,
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware(allowedOrigins))

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.db.Ping(ctx); err != nil {
			writeErr(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	// OAuth2 browser login & BFF session endpoints (Cookie based)
	r.Get("/auth/login", s.oauthH.HandleLogin)
	r.Get("/auth/mgl/callback", s.oauthH.HandleCallback)
	r.Get("/api/v1/auth/session", s.oauthH.HandleSession)
	r.Post("/api/v1/auth/logout", s.oauthH.HandleLogout)

	// Authenticated REST API (Bearer mgl-id Access Token)
	notifyLimiter := NewRateLimiter(5, 15)
	batchUserLimiter := NewRateLimiter(15, 30)
	inviteJoinLimiter := NewRateLimiter(0.5, 5)
	reactionLimiter := NewRateLimiter(5, 15)

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(middleware.Timeout(15 * time.Second))
		r.Use(s.verifier.Middleware)

		// Servers & Invites
		r.Get("/servers", s.handleListServers)
		r.Post("/servers", s.handleCreateServer)
		r.Patch("/servers/{server_id}", s.handleUpdateServer)
		r.Delete("/servers/{server_id}", s.handleArchiveServer)
		r.Get("/servers/{server_id}/members", s.handleListMembers)
		r.Patch("/servers/{server_id}/members/me", s.handleUpdateMyNickname)
		r.Patch("/servers/{server_id}/members/{user_id}", s.handleUpdateMemberRole)
		r.Delete("/servers/{server_id}/members/{user_id}", s.handleRemoveMember)
		r.Post("/servers/{server_id}/invites", s.handleCreateInvite)
		r.With(inviteJoinLimiter.Middleware).Post("/invites/{code}/join", s.handleJoinInvite)

		// Channels & Generic Event Bindings
		r.Get("/me/channels", s.handleListMyChannels)
		r.Get("/servers/{server_id}/channels", s.handleListChannels)
		r.Post("/servers/{server_id}/channels", s.handleCreateChannel)
		r.Patch("/channels/{channel_id}", s.handleUpdateChannel)
		r.Delete("/channels/{channel_id}", s.handleArchiveChannel)
		r.With(notifyLimiter.Middleware).Post("/channels/{channel_id}/notify", s.handleNotifyChannel)
		r.Get("/channels/{channel_id}/integrations", s.handleListIntegrations)
		r.Post("/channels/{channel_id}/integrations", s.handleBindIntegration)
		r.Delete("/channels/{channel_id}/integrations/{integration_id}", s.handleUnbindIntegration)
		r.Post("/channels/{channel_id}/reactions/batch", s.handleBatchReactions)
		r.With(reactionLimiter.Middleware).Post("/channels/{channel_id}/messages/{message_id}/reactions/toggle", s.handleToggleReaction)

		r.Get("/events/subjects", s.handleListEventSubjects)

		// Batch user profiles for rendering chat message authors
		r.With(batchUserLimiter.Middleware).Post("/users/batch", s.handleBatchUsers)

		// Web Push subscription proxy -> mgl-push (app_id="xamt")
		r.Get("/push/vapid-key", s.handleGetVAPIDKey)
		r.Get("/push/subscriptions", s.handleListPushSubscriptions)
		r.With(notifyLimiter.Middleware).Post("/push/subscriptions", s.handleSavePushSubscription)
		r.With(notifyLimiter.Middleware).Delete("/push/subscriptions", s.handleDeletePushSubscriptionByEndpoint)
		r.With(notifyLimiter.Middleware).Delete("/push/subscriptions/{subscription_id}", s.handleDeletePushSubscriptionByID)
	})

	return r
}

func (s *Server) handleListServers(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	items, err := s.serverSvc.ListMine(r.Context(), uid)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateServer(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	var req struct {
		Name        string     `json:"name"`
		Description string     `json:"description"`
		IconImageID *uuid.UUID `json:"icon_image_id"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	srv, err := s.serverSvc.Create(r.Context(), uid, req.Name, req.Description, req.IconImageID)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, srv)
}

func (s *Server) handleUpdateServer(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	serverID, err := uuid.Parse(chi.URLParam(r, "server_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid server_id")
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	srv, err := s.serverSvc.Update(r.Context(), uid, serverID, req.Name, req.Description)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, srv)
}

func (s *Server) handleArchiveServer(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	serverID, err := uuid.Parse(chi.URLParam(r, "server_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid server_id")
		return
	}
	if err := s.serverSvc.Archive(r.Context(), uid, serverID); err != nil {
		handleErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	serverID, err := uuid.Parse(chi.URLParam(r, "server_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid server_id")
		return
	}
	items, err := s.serverSvc.ListMembers(r.Context(), uid, serverID)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleUpdateMyNickname(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	serverID, err := uuid.Parse(chi.URLParam(r, "server_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid server_id")
		return
	}
	var req struct {
		Nickname string `json:"nickname"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	nickname, err := s.serverSvc.UpdateMyNickname(r.Context(), uid, serverID, req.Nickname)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"nickname": nickname})
}

func (s *Server) handleUpdateMemberRole(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	serverID, err := uuid.Parse(chi.URLParam(r, "server_id"))
	targetID, err2 := uuid.Parse(chi.URLParam(r, "user_id"))
	if err != nil || err2 != nil {
		writeErr(w, http.StatusBadRequest, "invalid uuid")
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	if err := s.serverSvc.UpdateMemberRole(r.Context(), uid, serverID, targetID, req.Role); err != nil {
		handleErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	serverID, err := uuid.Parse(chi.URLParam(r, "server_id"))
	targetID, err2 := uuid.Parse(chi.URLParam(r, "user_id"))
	if err != nil || err2 != nil {
		writeErr(w, http.StatusBadRequest, "invalid uuid")
		return
	}
	if err := s.serverSvc.RemoveMember(r.Context(), uid, serverID, targetID); err != nil {
		handleErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	serverID, err := uuid.Parse(chi.URLParam(r, "server_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid server_id")
		return
	}
	var req struct {
		MaxUses    int `json:"max_uses"`
		TTLSeconds int `json:"ttl_seconds"`
	}
	if err := decodeJSON(w, r, &req, true); err != nil {
		writeDecodeErr(w, err)
		return
	}
	inv, err := s.serverSvc.CreateInvite(r.Context(), uid, serverID, req.MaxUses, time.Duration(req.TTLSeconds)*time.Second)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, inv)
}

func (s *Server) handleJoinInvite(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	serverID, err := s.serverSvc.JoinByInvite(r.Context(), uid, chi.URLParam(r, "code"))
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"server_id": serverID})
}

func (s *Server) handleListMyChannels(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	items, err := s.channelSvc.ListMyChannels(r.Context(), uid)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleListChannels(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	serverID, err := uuid.Parse(chi.URLParam(r, "server_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid server_id")
		return
	}
	items, err := s.channelSvc.ListByServer(r.Context(), uid, serverID)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	serverID, err := uuid.Parse(chi.URLParam(r, "server_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid server_id")
		return
	}
	var req struct {
		Name  string `json:"name"`
		Topic string `json:"topic"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	ch, err := s.channelSvc.Create(r.Context(), uid, serverID, req.Name, req.Topic)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ch)
}

func (s *Server) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	channelID, err := uuid.Parse(chi.URLParam(r, "channel_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid channel_id")
		return
	}
	var req struct {
		Name  string `json:"name"`
		Topic string `json:"topic"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	ch, err := s.channelSvc.Update(r.Context(), uid, channelID, req.Name, req.Topic)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ch)
}

func (s *Server) handleArchiveChannel(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	channelID, err := uuid.Parse(chi.URLParam(r, "channel_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid channel_id")
		return
	}
	if err := s.channelSvc.Archive(r.Context(), uid, channelID); err != nil {
		handleErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleNotifyChannel(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	channelID, err := uuid.Parse(chi.URLParam(r, "channel_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid channel_id")
		return
	}
	var req channel.MessageNotifyInput
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	if err := s.channelSvc.NotifyMessageEvent(r.Context(), uid, channelID, req); err != nil {
		handleErr(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleListIntegrations(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	isAdmin := auth.IsAdminFromContext(r.Context())
	channelID, err := uuid.Parse(chi.URLParam(r, "channel_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid channel_id")
		return
	}
	items, err := s.channelSvc.ListIntegrations(r.Context(), uid, isAdmin, channelID)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleListEventSubjects(w http.ResponseWriter, r *http.Request) {
	isAdmin := auth.IsAdminFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"items": s.routesCfg.AvailableSubjects(isAdmin),
	})
}

func (s *Server) handleBindIntegration(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	isAdmin := auth.IsAdminFromContext(r.Context())
	channelID, err := uuid.Parse(chi.URLParam(r, "channel_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid channel_id")
		return
	}
	var req struct {
		EventSubject string `json:"event_subject"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	integ, err := s.channelSvc.BindEventSubject(r.Context(), uid, isAdmin, channelID, req.EventSubject)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, integ)
}

func (s *Server) handleUnbindIntegration(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	isAdmin := auth.IsAdminFromContext(r.Context())
	channelID, err := uuid.Parse(chi.URLParam(r, "channel_id"))
	integID, err2 := uuid.Parse(chi.URLParam(r, "integration_id"))
	if err != nil || err2 != nil {
		writeErr(w, http.StatusBadRequest, "invalid uuid")
		return
	}
	if err := s.channelSvc.UnbindEventSubject(r.Context(), uid, isAdmin, channelID, integID); err != nil {
		handleErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBatchReactions(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	channelID, err := uuid.Parse(chi.URLParam(r, "channel_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid channel_id")
		return
	}
	var req struct {
		MessageIDs []uuid.UUID `json:"message_ids"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	if len(req.MessageIDs) > 200 {
		writeErr(w, http.StatusBadRequest, "too many message_ids")
		return
	}
	items, err := s.channelSvc.ListReactions(r.Context(), uid, channelID, req.MessageIDs)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleToggleReaction(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	channelID, err := uuid.Parse(chi.URLParam(r, "channel_id"))
	messageID, err2 := uuid.Parse(chi.URLParam(r, "message_id"))
	if err != nil || err2 != nil {
		writeErr(w, http.StatusBadRequest, "invalid uuid")
		return
	}
	var req struct {
		Emoji string `json:"emoji"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	reactions, err := s.channelSvc.ToggleReaction(r.Context(), uid, channelID, messageID, req.Emoji)
	if err != nil {
		handleErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reactions": reactions})
}

func (s *Server) handleBatchUsers(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserIDFromContext(r.Context())
	var req struct {
		UserIDs []uuid.UUID `json:"user_ids"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	if len(req.UserIDs) > 100 {
		writeErr(w, http.StatusBadRequest, "too many user_ids")
		return
	}
	if len(req.UserIDs) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"items": []auth.UserProfile{}})
		return
	}

	rows, err := s.db.Query(r.Context(), `
		SELECT u.user_id, u.username, u.display_name, u.avatar_url, u.status
		FROM users u
		WHERE u.user_id = ANY($1)
		  AND (
		    u.user_id = $2
		    OR EXISTS (
		      SELECT 1
		      FROM server_members m1
		      JOIN server_members m2 ON m2.server_id = m1.server_id
		      JOIN servers s ON s.server_id = m1.server_id
		      WHERE m1.user_id = $2
		        AND m2.user_id = u.user_id
		        AND s.archived_at IS NULL
		    )
		  )
	`, req.UserIDs, uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	items := make([]auth.UserProfile, 0, len(req.UserIDs))
	for rows.Next() {
		var u auth.UserProfile
		if err := rows.Scan(&u.UserID, &u.Username, &u.DisplayName, &u.AvatarURL, &u.Status); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal error")
			return
		}
		items = append(items, u)
	}
	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGetVAPIDKey(w http.ResponseWriter, r *http.Request) {
	if s.pushCli == nil || !s.pushCli.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "public_key": ""})
		return
	}
	pubKey, enabled, err := s.pushCli.GetVAPIDPublicKey(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "public_key": ""})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":    enabled,
		"public_key": pubKey,
	})
}

func (s *Server) handleListPushSubscriptions(w http.ResponseWriter, r *http.Request) {
	if s.pushCli == nil || !s.pushCli.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{"items": []pushclient.SubscriptionSummary{}})
		return
	}
	uid, _ := auth.UserIDFromContext(r.Context())
	items, err := s.pushCli.ListSubscriptions(r.Context(), uid)
	if err != nil {
		handlePushErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleSavePushSubscription(w http.ResponseWriter, r *http.Request) {
	if s.pushCli == nil || !s.pushCli.Enabled() {
		writeErr(w, http.StatusServiceUnavailable, "web push is not configured")
		return
	}
	uid, _ := auth.UserIDFromContext(r.Context())
	var req pushclient.RegisterInput
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	res, err := s.pushCli.RegisterSubscription(r.Context(), uid, req)
	if err != nil {
		handlePushErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         res.ID,
		"status":     res.Status,
		"subscribed": true,
	})
}

func (s *Server) handleDeletePushSubscriptionByEndpoint(w http.ResponseWriter, r *http.Request) {
	if s.pushCli == nil || !s.pushCli.Enabled() {
		writeJSON(w, http.StatusOK, map[string]bool{"subscribed": false})
		return
	}
	uid, _ := auth.UserIDFromContext(r.Context())
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := decodeJSON(w, r, &req, false); err != nil {
		writeDecodeErr(w, err)
		return
	}
	if err := s.pushCli.DeleteSubscriptionByEndpoint(r.Context(), uid, req.Endpoint); err != nil {
		handlePushErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"subscribed": false})
}

func (s *Server) handleDeletePushSubscriptionByID(w http.ResponseWriter, r *http.Request) {
	if s.pushCli == nil || !s.pushCli.Enabled() {
		writeJSON(w, http.StatusOK, map[string]bool{"subscribed": false})
		return
	}
	uid, _ := auth.UserIDFromContext(r.Context())
	subID, err := uuid.Parse(chi.URLParam(r, "subscription_id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid subscription_id")
		return
	}
	if err := s.pushCli.DeleteSubscriptionByID(r.Context(), uid, subID); err != nil {
		handlePushErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"subscribed": false})
}

func handlePushErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pushclient.ErrInvalidInput):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, pushclient.ErrForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, pushclient.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	default:
		writeErr(w, http.StatusServiceUnavailable, "push service unavailable")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	err := json.NewDecoder(r.Body).Decode(dst)
	if allowEmpty && errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func writeDecodeErr(w http.ResponseWriter, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeErr(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	writeErr(w, http.StatusBadRequest, "invalid json")
}

func corsMiddleware(allowed []string) func(http.Handler) http.Handler {
	exactAllowed := make(map[string]struct{}, len(allowed))
	for _, a := range allowed {
		o := strings.TrimRight(strings.TrimSpace(a), "/")
		if o != "" && o != "*" {
			exactAllowed[o] = struct{}{}
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}

			isPreflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
			w.Header().Add("Vary", "Origin")
			if isPreflight {
				w.Header().Add("Vary", "Access-Control-Request-Method")
				w.Header().Add("Vary", "Access-Control-Request-Headers")
			}

			if _, ok := exactAllowed[origin]; !ok {
				if isPreflight {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			if isPreflight {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func handleErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, server.ErrInvalidInput), errors.Is(err, channel.ErrInvalidInput):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, server.ErrForbidden), errors.Is(err, channel.ErrForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, server.ErrNotFound), errors.Is(err, channel.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, server.ErrInviteExpired):
		writeErr(w, http.StatusGone, err.Error())
	default:
		slog.Error("http api internal error", "error", err)
		writeErr(w, http.StatusInternalServerError, "internal server error")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
