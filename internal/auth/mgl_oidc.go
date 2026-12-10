package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"

	"xamt-server/internal/config"
	"xamt-server/internal/domain"
)

const (
	mglProviderName = "mgl_id"
	oidcTxnTTL      = 10 * time.Minute
)

var (
	ErrMglIDDisabled      = errors.New("mgl_id_disabled")
	ErrInvalidRedirectURI = errors.New("invalid_redirect_uri")
	ErrInvalidOIDCState   = errors.New("invalid_oidc_state")
	ErrOIDCExpired        = errors.New("oidc_transaction_expired")
	ErrMglLoginFailed     = errors.New("mgl_login_failed")

	nonUsernameRe = regexp.MustCompile(`[^a-z0-9_]+`)
)

type oidcTransaction struct {
	Purpose        string
	State          string
	Nonce          string
	Verifier       string
	RedirectURI    string // OIDC redirect_uri registered with Mgl ID
	SpaRedirectURI string // browser SPA return URL (http(s) bridge only)
	ExpiresAt      time.Time
}

type MglOIDCService struct {
	cfg    *config.Config
	pool   *pgxpool.Pool
	tokens *TokenStore
	http   *http.Client // direct dial; never inherit HTTP(S)_PROXY

	providerMu sync.RWMutex
	provider   *oidc.Provider

	txnMu sync.Mutex
	txns  map[string]oidcTransaction
}

func NewMglOIDCService(cfg *config.Config, pool *pgxpool.Pool, tokens *TokenStore) *MglOIDCService {
	return &MglOIDCService{
		cfg:    cfg,
		pool:   pool,
		tokens: tokens,
		http:   newDirectHTTPClient(),
		txns:   make(map[string]oidcTransaction),
	}
}

// newDirectHTTPClient bypasses ambient HTTP(S)_PROXY / ALL_PROXY. Dev shells often
// point those at Clash; Tailscale CGNAT (100.x) then comes back as 502 Bad Gateway.
func newDirectHTTPClient() *http.Client {
	transport := &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		MaxIdleConns:          16,
		IdleConnTimeout:       60 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
	}
}

func (s *MglOIDCService) oidcContext(parent context.Context) context.Context {
	ctx := oidc.ClientContext(parent, s.http)
	return context.WithValue(ctx, oauth2.HTTPClient, s.http)
}

func (s *MglOIDCService) Enabled() bool {
	return s.cfg.MglIDIssuer != "" && s.cfg.MglIDClientID != "" && s.cfg.MglIDClientSecret != ""
}

func (s *MglOIDCService) AllowedRedirectURIs() []string {
	return s.cfg.AllowedRedirectURIs
}

func (s *MglOIDCService) IsAllowedRedirectURI(uri string) bool {
	return slices.Contains(s.cfg.AllowedRedirectURIs, strings.TrimSpace(uri))
}

func (s *MglOIDCService) getProvider(ctx context.Context) (*oidc.Provider, error) {
	s.providerMu.RLock()
	p := s.provider
	s.providerMu.RUnlock()
	if p != nil {
		return p, nil
	}

	s.providerMu.Lock()
	defer s.providerMu.Unlock()
	if s.provider != nil {
		return s.provider, nil
	}

	issuer := strings.TrimRight(strings.TrimSpace(s.cfg.MglIDIssuer), "/")
	// Detach from request cancellation; discovery should not fail because the
	// browser aborted a previous attempt mid-flight.
	discCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	discCtx = s.oidcContext(discCtx)

	discovered, err := oidc.NewProvider(discCtx, issuer)
	if err != nil {
		return nil, fmt.Errorf("issuer=%s: %w", issuer, err)
	}
	s.provider = discovered
	return discovered, nil
}

func (s *MglOIDCService) AuthorizeURL(ctx context.Context, redirectURI string) (urlStr, state string, expiresAt time.Time, err error) {
	if !s.Enabled() {
		return "", "", time.Time{}, ErrMglIDDisabled
	}

	// SPA / native return URL from the client (allow-listed).
	spaRedirectURI := strings.TrimSpace(redirectURI)
	if spaRedirectURI == "" && len(s.cfg.AllowedRedirectURIs) > 0 {
		spaRedirectURI = s.cfg.AllowedRedirectURIs[0]
	}
	if !slices.Contains(s.cfg.AllowedRedirectURIs, spaRedirectURI) {
		return "", "", time.Time{}, ErrInvalidRedirectURI
	}

	// Match Phoenix: browser http(s) SPA callbacks use the server-registered
	// OIDC redirect_uri; the SPA URI is stored and used after token exchange.
	oidcRedirectURI := spaRedirectURI
	storedSpa := ""
	if strings.HasPrefix(spaRedirectURI, "http://") || strings.HasPrefix(spaRedirectURI, "https://") {
		oidcRedirectURI = strings.TrimSpace(s.cfg.MglIDRedirectURI)
		if oidcRedirectURI == "" {
			return "", "", time.Time{}, ErrInvalidRedirectURI
		}
		storedSpa = spaRedirectURI
	}

	provider, err := s.getProvider(ctx)
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("oidc discovery: %w", err)
	}

	state, err = randomBase64URL(24)
	if err != nil {
		return "", "", time.Time{}, err
	}
	nonce, err := randomBase64URL(24)
	if err != nil {
		return "", "", time.Time{}, err
	}
	verifier := oauth2.GenerateVerifier()
	expiresAt = time.Now().UTC().Add(oidcTxnTTL)

	oauthCfg := oauth2.Config{
		ClientID:     s.cfg.MglIDClientID,
		ClientSecret: s.cfg.MglIDClientSecret,
		RedirectURL:  oidcRedirectURI,
		Endpoint:     provider.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
	}

	authURL := oauthCfg.AuthCodeURL(
		state,
		oauth2.S256ChallengeOption(verifier),
		oidc.Nonce(nonce),
	)

	s.putTxn(oidcTransaction{
		Purpose:        "login",
		State:          state,
		Nonce:          nonce,
		Verifier:       verifier,
		RedirectURI:    oidcRedirectURI,
		SpaRedirectURI: storedSpa,
		ExpiresAt:      expiresAt,
	})

	return authURL, state, expiresAt, nil
}

func (s *MglOIDCService) CompleteLogin(ctx context.Context, code, state string) (rawToken string, user domain.UserDTO, spaRedirectURI string, err error) {
	if !s.Enabled() {
		return "", domain.UserDTO{}, "", ErrMglIDDisabled
	}

	txn, err := s.takeTxn(state)
	if err != nil {
		return "", domain.UserDTO{}, "", err
	}
	if txn.Purpose != "login" {
		return "", domain.UserDTO{}, "", ErrInvalidOIDCState
	}
	spaRedirectURI = txn.SpaRedirectURI

	fail := func(stage string, cause error) (string, domain.UserDTO, string, error) {
		log.Printf("auth: CompleteLogin failed stage=%s spa=%q err=%v", stage, spaRedirectURI, cause)
		return "", domain.UserDTO{}, spaRedirectURI, ErrMglLoginFailed
	}

	provider, err := s.getProvider(ctx)
	if err != nil {
		return fail("discovery", err)
	}

	oauthCfg := oauth2.Config{
		ClientID:     s.cfg.MglIDClientID,
		ClientSecret: s.cfg.MglIDClientSecret,
		RedirectURL:  txn.RedirectURI,
		Endpoint:     provider.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
	}

	exchCtx := s.oidcContext(ctx)
	tok, err := oauthCfg.Exchange(exchCtx, code, oauth2.VerifierOption(txn.Verifier))
	if err != nil {
		return fail("token_exchange", err)
	}

	rawIDToken, ok := tok.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return fail("missing_id_token", errors.New("id_token absent in token response"))
	}

	verifier := provider.Verifier(&oidc.Config{ClientID: s.cfg.MglIDClientID})
	idToken, err := verifier.Verify(exchCtx, rawIDToken)
	if err != nil {
		return fail("id_token_verify", err)
	}
	if idToken.Nonce != txn.Nonce {
		return fail("nonce_mismatch", fmt.Errorf("got %q want %q", idToken.Nonce, txn.Nonce))
	}

	var claims struct {
		Subject           string `json:"sub"`
		PreferredUsername string `json:"preferred_username"`
		Name              string `json:"name"`
		Picture           string `json:"picture"`
	}
	if err := idToken.Claims(&claims); err != nil || claims.Subject == "" {
		return fail("claims", err)
	}

	user, err = s.findOrProvisionUser(ctx, idToken.Issuer, claims.Subject, claims.PreferredUsername, claims.Name, claims.Picture)
	if err != nil {
		return fail("provision_user", err)
	}

	rawToken, err = s.tokens.IssueAPIToken(ctx, user.ID)
	if err != nil {
		return fail("issue_api_token", err)
	}
	return rawToken, user, spaRedirectURI, nil
}

func (s *MglOIDCService) findOrProvisionUser(
	ctx context.Context,
	issuer, subject, preferredUsername, displayName, avatar string,
) (domain.UserDTO, error) {
	// 1. Lookup existing linked identity
	var u domain.UserDTO
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
		       u.status_emoji, u.status_text, u.global_role, u.is_bot
		FROM user_identities ui
		JOIN users u ON u.id = ui.user_id
		WHERE ui.provider = $1 AND ui.issuer = $2 AND ui.subject = $3
		LIMIT 1
	`, mglProviderName, issuer, subject).Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.Avatar,
		&u.StatusEmoji, &u.StatusText, &u.GlobalRole, &u.IsBot,
	)
	if err == nil {
		u.DisplayName = u.EffectiveDisplayName()
		return u, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.UserDTO{}, err
	}

	// 2. Provision a new user + identity atomically
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.UserDTO{}, err
	}
	defer tx.Rollback(ctx)

	baseName := sanitizeUsername(preferredUsername)
	if baseName == "" {
		baseName = "user_" + subject[:min(8, len(subject))]
	}
	username, err := pickUniqueUsername(ctx, tx, baseName)
	if err != nil {
		return domain.UserDTO{}, err
	}

	if strings.TrimSpace(displayName) == "" {
		displayName = username
	}
	var avatarPtr *string
	if strings.TrimSpace(avatar) != "" {
		avatarPtr = &avatar
	}

	userID := uuid.NewString()
	now := time.Now().UTC()

	_, err = tx.Exec(ctx, `
		INSERT INTO users (id, username, display_name, avatar, global_role, is_bot, inserted_at, updated_at)
		VALUES ($1, $2, $3, $4, 'user', false, $5, $5)
	`, userID, username, displayName, avatarPtr, now)
	if err != nil {
		return domain.UserDTO{}, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO user_identities (id, user_id, provider, issuer, subject, provider_username, inserted_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
	`, uuid.NewString(), userID, mglProviderName, issuer, subject, preferredUsername, now)
	if err != nil {
		return domain.UserDTO{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.UserDTO{}, err
	}

	return domain.UserDTO{
		ID:          userID,
		Username:    username,
		DisplayName: displayName,
		Avatar:      avatarPtr,
		GlobalRole:  "user",
		IsBot:       false,
	}, nil
}

func (s *MglOIDCService) putTxn(txn oidcTransaction) {
	s.txnMu.Lock()
	defer s.txnMu.Unlock()
	now := time.Now().UTC()
	if len(s.txns) > 1000 {
		for k, v := range s.txns {
			if now.After(v.ExpiresAt) {
				delete(s.txns, k)
			}
		}
	}
	s.txns[txn.State] = txn
}

// Atomic read-and-delete so an OIDC state cannot be replayed concurrently.
func (s *MglOIDCService) takeTxn(state string) (oidcTransaction, error) {
	s.txnMu.Lock()
	defer s.txnMu.Unlock()
	txn, ok := s.txns[state]
	if !ok {
		return oidcTransaction{}, ErrInvalidOIDCState
	}
	delete(s.txns, state)
	if time.Now().UTC().After(txn.ExpiresAt) {
		return oidcTransaction{}, ErrOIDCExpired
	}
	return txn, nil
}

func randomBase64URL(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func sanitizeUsername(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = nonUsernameRe.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	if len(s) > 24 {
		s = s[:24]
	}
	return s
}

func pickUniqueUsername(ctx context.Context, tx pgx.Tx, base string) (string, error) {
	candidate := base
	for i := 0; i < 6; i++ {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE username = $1)`, candidate).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
		suffix, _ := randomBase64URL(3)
		candidate = base + "_" + strings.ToLower(nonUsernameRe.ReplaceAllString(suffix, ""))
	}
	return base + "_" + uuid.NewString()[:6], nil
}
