package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Config struct {
	Addr           string
	DatabaseURL    string
	FrontendURL    string
	AllowedOrigins []string
	SessionSecret  string
	SecureCookie   bool

	// mgl-id OAuth2 / OIDC configuration
	MglIDBaseURL      string
	MglIDPublicURL    string
	MglIDClientID     string
	MglIDClientSecret string
	MglIDRedirectURI  string
	AuthCacheTTL      time.Duration

	// mgl-messaging internal API configuration
	MessagingInternalURL string
	MessagingServiceName string
	MessagingToken       string
	SystemSenderID       uuid.UUID

	// mgl-event-bus configuration
	EventBusEnabled   bool
	EventBusEndpoint  string
	EventBusUser      string
	EventBusPassword  string
	EventBusToken     string
	EventBusTLSCA     string
	EventRoutesConfig string

	// Platform-level admin users allowed to view/bind admin_only event subjects
	AdminUserIDs []uuid.UUID

	// mgl-notification internal API (optional: empty URL skips notify dispatch)
	NotificationBaseURL      string
	NotificationServiceName  string
	NotificationServiceToken string

	// mgl-push internal API
	PushEndpoint     string
	PushServiceName  string
	PushServiceToken string
}

func Load() (Config, error) {
	sysSender, err := uuid.Parse(getEnv("SYSTEM_SENDER_ID", "00000000-0000-0000-0000-000000000001"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid SYSTEM_SENDER_ID: %w", err)
	}

	adminUserIDs, err := getEnvUUIDList("XAMT_ADMIN_USER_IDS")
	if err != nil {
		return Config{}, fmt.Errorf("invalid XAMT_ADMIN_USER_IDS: %w", err)
	}

	mglIDBase := strings.TrimRight(getEnv("MGL_ID_BASE_URL", "http://127.0.0.1:4004"), "/")
	cfg := Config{
		Addr:                     getEnv("SERVER_ADDR", ":4002"),
		DatabaseURL:              strings.TrimSpace(os.Getenv("DATABASE_URL")),
		FrontendURL:              strings.TrimRight(getEnv("FRONTEND_URL", "http://127.0.0.1:5173"), "/"),
		AllowedOrigins:           getEnvOriginList("CORS_ALLOWED_ORIGINS", []string{"http://127.0.0.1:5173", "http://localhost:5173"}),
		SessionSecret:            strings.TrimSpace(os.Getenv("SESSION_SECRET")),
		SecureCookie:             getEnvBool("SECURE_COOKIE", false),
		MglIDBaseURL:             mglIDBase,
		MglIDPublicURL:           strings.TrimRight(getEnv("MGL_ID_PUBLIC_URL", mglIDBase), "/"),
		MglIDClientID:            strings.TrimSpace(os.Getenv("MGL_ID_CLIENT_ID")),
		MglIDClientSecret:        strings.TrimSpace(os.Getenv("MGL_ID_CLIENT_SECRET")),
		MglIDRedirectURI:         strings.TrimSpace(os.Getenv("MGL_ID_REDIRECT_URI")),
		AuthCacheTTL:             getEnvDuration("AUTH_INTROSPECT_CACHE_TTL", 30*time.Second),
		MessagingInternalURL:     strings.TrimRight(getEnv("MGL_MESSAGING_INTERNAL_URL", "http://127.0.0.1:4003"), "/"),
		MessagingServiceName:     getEnv("MGL_MESSAGING_SERVICE_NAME", "xamt"),
		MessagingToken:           strings.TrimSpace(os.Getenv("MGL_MESSAGING_SERVICE_TOKEN")),
		SystemSenderID:           sysSender,
		EventBusEnabled:          getEnvBool("EVENT_BUS_ENABLED", false),
		EventBusEndpoint:         getEnv("MGL_EVENT_BUS_ENDPOINT", "nats://127.0.0.1:4222"),
		EventBusUser:             getEnv("MGL_EVENT_BUS_USER", "xamt"),
		EventBusPassword:         strings.TrimSpace(os.Getenv("MGL_EVENT_BUS_PASSWORD")),
		EventBusToken:            strings.TrimSpace(os.Getenv("MGL_EVENT_BUS_TOKEN")),
		EventBusTLSCA:            strings.TrimSpace(os.Getenv("MGL_EVENT_BUS_TLS_CA")),
		EventRoutesConfig:        strings.TrimSpace(os.Getenv("EVENT_ROUTES_CONFIG")),
		AdminUserIDs:             adminUserIDs,
		NotificationBaseURL:      strings.TrimRight(strings.TrimSpace(os.Getenv("NOTIFICATION_BASE_URL")), "/"),
		NotificationServiceName:  getEnv("NOTIFICATION_SERVICE_NAME", "xamt"),
		NotificationServiceToken: strings.TrimSpace(os.Getenv("NOTIFICATION_SERVICE_TOKEN")),
		PushEndpoint:             strings.TrimRight(strings.TrimSpace(os.Getenv("MGL_PUSH_ENDPOINT")), "/"),
		PushServiceName:          getEnv("MGL_PUSH_SERVICE_NAME", "xamt"),
		PushServiceToken:         strings.TrimSpace(os.Getenv("MGL_PUSH_SERVICE_TOKEN")),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if len(cfg.SessionSecret) < 32 {
		return Config{}, fmt.Errorf("SESSION_SECRET must be at least 32 characters")
	}
	if cfg.MglIDClientID == "" || cfg.MglIDClientSecret == "" || cfg.MglIDRedirectURI == "" {
		return Config{}, fmt.Errorf("MGL_ID_CLIENT_ID, MGL_ID_CLIENT_SECRET, and MGL_ID_REDIRECT_URI are required")
	}
	if cfg.MessagingToken == "" {
		return Config{}, fmt.Errorf("MGL_MESSAGING_SERVICE_TOKEN is required")
	}
	for _, origin := range cfg.AllowedOrigins {
		if origin == "*" {
			return Config{}, fmt.Errorf("CORS_ALLOWED_ORIGINS must not contain '*' because BFF auth uses credentials")
		}
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

func getEnvOriginList(key string, fallback []string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if t := strings.TrimRight(strings.TrimSpace(p), "/"); t != "" {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}

func getEnvUUIDList(key string) ([]uuid.UUID, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil, nil
	}
	var out []uuid.UUID
	for _, part := range strings.Split(raw, ",") {
		s := strings.TrimSpace(part)
		if s == "" {
			continue
		}
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, fmt.Errorf("invalid uuid %q: %w", s, err)
		}
		out = append(out, id)
	}
	return out, nil
}
