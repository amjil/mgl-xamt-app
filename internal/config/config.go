package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Port                 string
	DatabaseURL          string
	SecretKeyBase        string
	MglIDIssuer          string
	MglIDClientID        string
	MglIDClientSecret    string
	MglIDRedirectURI     string   // OIDC redirect registered on Mgl ID (server bridge)
	AllowedRedirectURIs  []string // SPA / native callback allow-list
	AllowedWSOrigins     []string
	StorageDir           string
	AllowPrivateWebhooks bool // env: ALLOW_PRIVATE_WEBHOOKS=true
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:                 envOr("PORT", "4002"),
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		SecretKeyBase:        os.Getenv("SECRET_KEY_BASE"),
		MglIDIssuer:          os.Getenv("MGL_ID_ISSUER"),
		MglIDClientID:        os.Getenv("MGL_ID_CLIENT_ID"),
		MglIDClientSecret:    os.Getenv("MGL_ID_CLIENT_SECRET"),
		MglIDRedirectURI:     envOr("MGL_ID_REDIRECT_URI", "http://100.64.0.8:4002/auth/mgl/callback"),
		AllowedRedirectURIs:  splitCSV(os.Getenv("MGL_ID_CLIENT_REDIRECT_URIS")),
		AllowedWSOrigins:     splitCSV(os.Getenv("WS_ALLOWED_ORIGINS")),
		StorageDir:           envOr("STORAGE_DIR", "../priv/uploads"),
		AllowPrivateWebhooks: strings.EqualFold(strings.TrimSpace(os.Getenv("ALLOW_PRIVATE_WEBHOOKS")), "true"),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
