package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	busclient "github.com/amjil/mgl-event-bus/pkg/client"
	busconfig "github.com/amjil/mgl-event-bus/pkg/config"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt/internal/auth"
	"xamt/internal/channel"
	"xamt/internal/config"
	"xamt/internal/events"
	"xamt/internal/httpapi"
	"xamt/internal/messagingclient"
	"xamt/internal/notify"
	"xamt/internal/pushclient"
	"xamt/internal/server"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("connect postgres failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		logger.Error("ping postgres failed", "error", err)
		os.Exit(1)
	}

	msgCli := messagingclient.NewHTTPClient(
		cfg.MessagingInternalURL,
		cfg.MessagingServiceName,
		cfg.MessagingToken,
		cfg.SystemSenderID,
	)

	routesCfg, err := events.LoadRoutesFile(cfg.EventRoutesConfig)
	if err != nil {
		logger.Error("load event routes failed", "error", err)
		os.Exit(1)
	}

	verifier := auth.NewVerifier(
		cfg.MglIDBaseURL,
		cfg.MglIDClientID,
		cfg.MglIDClientSecret,
		cfg.AuthCacheTTL,
		cfg.AdminUserIDs,
	)
	oauthH := auth.NewOAuthHandler(pool, auth.OAuthConfig{
		InternalBaseURL: cfg.MglIDBaseURL,
		PublicBaseURL:   cfg.MglIDPublicURL,
		ClientID:        cfg.MglIDClientID,
		ClientSecret:    cfg.MglIDClientSecret,
		RedirectURI:     cfg.MglIDRedirectURI,
		FrontendURL:     cfg.FrontendURL,
		SessionSecret:   cfg.SessionSecret,
		SecureCookie:    cfg.SecureCookie,
		AdminUserIDs:    cfg.AdminUserIDs,
		AdminChecker: func(ctx context.Context, accessToken string) bool {
			_, isAdmin, err := verifier.VerifyToken(ctx, accessToken)
			return err == nil && isAdmin
		},
	})

	serverSvc := server.NewService(pool, msgCli, logger)
	notifyCli := notify.NewClient(
		cfg.NotificationBaseURL,
		cfg.NotificationServiceName,
		cfg.NotificationServiceToken,
	)
	var notifier channel.Notifier
	if notifyCli != nil {
		notifier = notifyCli
	}
	channelSvc := channel.NewService(pool, msgCli, routesCfg, notifier)
	serverSvc.SetOnMemberRemoved(channelSvc.InvalidateUserMembership)

	var pushCli *pushclient.Client
	if cfg.PushEndpoint != "" && cfg.PushServiceToken != "" {
		pushCli = pushclient.NewClient(cfg.PushEndpoint, cfg.PushServiceName, cfg.PushServiceToken)
	}

	var bus *busclient.Client
	if cfg.EventBusEnabled {
		bus, err = busclient.Connect(busconfig.Config{
			ServiceName: "xamt",
			URL:         cfg.EventBusEndpoint,
			Username:    cfg.EventBusUser,
			Password:    cfg.EventBusPassword,
			Token:       cfg.EventBusToken,
			TLSCAFile:   cfg.EventBusTLSCA,
			Logger:      logger,
		})
		if err != nil {
			logger.Error("connect mgl-event-bus failed", "error", err)
			os.Exit(1)
		}

		if err := events.RegisterIdentityConsumer(ctx, bus, pool, verifier, logger); err != nil {
			logger.Error("register identity consumer failed", "error", err)
			os.Exit(1)
		}

		if err := events.RegisterNoticeRoutes(ctx, bus, pool, msgCli, notifier, routesCfg, logger); err != nil {
			logger.Error("register notice routes failed", "error", err)
			os.Exit(1)
		}
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		oauthH.RunCleanup(ctx, 6*time.Hour, logger)
	}()

	router := httpapi.NewRouter(pool, oauthH, verifier, serverSvc, channelSvc, routesCfg, pushCli, cfg.AllowedOrigins)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("xamt server started", "addr", cfg.Addr, "event_bus", cfg.EventBusEnabled)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	wg.Wait()
	if bus != nil {
		_ = bus.Close(shutdownCtx)
	}
}
