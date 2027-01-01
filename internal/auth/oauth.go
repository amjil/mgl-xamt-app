package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	SessionCookieName = "xamt_session"
	OAuthStateCookie  = "xamt_oauth_state"
	SessionTTL        = 30 * 24 * time.Hour
)

type OAuthConfig struct {
	InternalBaseURL string
	PublicBaseURL   string
	ClientID        string
	ClientSecret    string
	RedirectURI     string
	FrontendURL     string
	SessionSecret   string
	SecureCookie    bool
	AdminUserIDs    []uuid.UUID
	AdminChecker    func(ctx context.Context, accessToken string) bool
}

type UserProfile struct {
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	Status      string    `json:"status"`
	IsAdmin     bool      `json:"is_admin,omitempty"`
}

type SessionResponse struct {
	User        UserProfile `json:"user"`
	AccessToken string      `json:"access_token"`
	ExpiresAt   time.Time   `json:"expires_at"`
}

type refreshCall struct {
	done      chan struct{}
	accessTok string
	expiresAt time.Time
	err       error
}

type OAuthHandler struct {
	db         *pgxpool.Pool
	cfg        OAuthConfig
	encKey     []byte
	httpClient *http.Client

	refreshMu     sync.Mutex
	refreshFlight map[string]*refreshCall
}

func NewOAuthHandler(db *pgxpool.Pool, cfg OAuthConfig) *OAuthHandler {
	sum := sha256.Sum256([]byte(cfg.SessionSecret))
	return &OAuthHandler{
		db:            db,
		cfg:           cfg,
		encKey:        sum[:],
		httpClient:    &http.Client{Timeout: 8 * time.Second},
		refreshFlight: make(map[string]*refreshCall),
	}
}

type pkceCookiePayload struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
	Next     string `json:"n"`
}

// HandleLogin redirects the browser to mgl-id /oauth/authorize with PKCE S256.
func (h *OAuthHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	state := randomURLToken(24)
	verifier := randomURLToken(48)
	next := sanitizeNext(r.URL.Query().Get("next"))

	cookieRaw, _ := json.Marshal(pkceCookiePayload{State: state, Verifier: verifier, Next: next})
	cookieEnc, err := encryptAESGCM(h.encKey, string(cookieRaw))
	if err != nil {
		writeAuthErr(w, http.StatusInternalServerError, "internal error")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookie,
		Value:    cookieEnc,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})

	challengeSum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])

	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", h.cfg.ClientID)
	q.Set("redirect_uri", h.cfg.RedirectURI)
	q.Set("scope", "openid profile email offline_access")
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")

	http.Redirect(w, r, h.cfg.PublicBaseURL+"/oauth/authorize?"+q.Encode(), http.StatusFound)
}

// HandleCallback exchanges the authorization code for mgl-id tokens and creates a BFF session.
func (h *OAuthHandler) HandleCallback(w http.ResponseWriter, r *http.Request) {
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		http.Redirect(w, r, h.cfg.FrontendURL+"/?auth_error="+url.QueryEscape(errParam), http.StatusSeeOther)
		return
	}

	stateCookie, err := r.Cookie(OAuthStateCookie)
	if err != nil || stateCookie.Value == "" {
		writeAuthErr(w, http.StatusBadRequest, "missing oauth state")
		return
	}
	clearCookie(w, OAuthStateCookie, h.cfg.SecureCookie)

	plainState, err := decryptAESGCM(h.encKey, stateCookie.Value)
	if err != nil {
		writeAuthErr(w, http.StatusBadRequest, "invalid oauth state")
		return
	}
	var pkce pkceCookiePayload
	if err := json.Unmarshal([]byte(plainState), &pkce); err != nil || pkce.State != r.URL.Query().Get("state") {
		writeAuthErr(w, http.StatusBadRequest, "state mismatch")
		return
	}

	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		writeAuthErr(w, http.StatusBadRequest, "missing authorization code")
		return
	}

	tok, err := h.exchangeCode(r.Context(), code, pkce.Verifier)
	if err != nil {
		writeAuthErr(w, http.StatusBadGateway, "token exchange failed")
		return
	}

	profile, err := h.fetchUserInfo(r.Context(), tok.AccessToken)
	if err != nil {
		writeAuthErr(w, http.StatusBadGateway, "userinfo failed")
		return
	}

	if err := h.upsertUser(r.Context(), profile); err != nil {
		writeAuthErr(w, http.StatusInternalServerError, "save user failed")
		return
	}

	rawSession := randomURLToken(32)
	if err := h.saveSession(r.Context(), rawSession, profile.UserID, tok); err != nil {
		writeAuthErr(w, http.StatusInternalServerError, "save session failed")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawSession,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(SessionTTL.Seconds()),
	})

	http.Redirect(w, r, h.cfg.FrontendURL+sanitizeNext(pkce.Next), http.StatusSeeOther)
}

// HandleSession returns the current user profile and a fresh mgl-id access token (auto-refreshing if near expiry).
func (h *OAuthHandler) HandleSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		writeAuthErr(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	sessHash := sha256Hex(c.Value)
	var (
		user       UserProfile
		accessEnc  string
		refreshEnc string
		accessExp  time.Time
		sessionExp time.Time
	)
	err = h.db.QueryRow(r.Context(), `
		SELECT u.user_id, u.username, u.display_name, u.avatar_url, u.status,
		       s.access_token_enc, s.refresh_token_enc, s.access_expires_at, s.session_expires_at
		FROM auth_sessions s
		JOIN users u ON u.user_id = s.user_id
		WHERE s.session_hash = $1
	`, sessHash).Scan(
		&user.UserID, &user.Username, &user.DisplayName, &user.AvatarURL, &user.Status,
		&accessEnc, &refreshEnc, &accessExp, &sessionExp,
	)
	if errors.Is(err, pgx.ErrNoRows) || time.Now().UTC().After(sessionExp) || user.Status != "active" {
		clearCookie(w, SessionCookieName, h.cfg.SecureCookie)
		writeAuthErr(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	if err != nil {
		writeAuthErr(w, http.StatusInternalServerError, "internal error")
		return
	}

	accessToken, err := decryptAESGCM(h.encKey, accessEnc)
	if err != nil {
		clearCookie(w, SessionCookieName, h.cfg.SecureCookie)
		writeAuthErr(w, http.StatusUnauthorized, "invalid session")
		return
	}

	// Coalesce concurrent refreshes for the same session to avoid refresh-token rotation races.
	if time.Until(accessExp) < 2*time.Minute && refreshEnc != "" {
		refreshToken, decErr := decryptAESGCM(h.encKey, refreshEnc)
		if decErr == nil && refreshToken != "" {
			if newAccess, newExp, refErr := h.refreshSessionCoalesced(r.Context(), sessHash, refreshToken); refErr == nil {
				accessToken = newAccess
				accessExp = newExp
			}
		}
	}

	// Never return an already-expired access token (e.g. when no refresh token exists or refresh failed).
	if time.Now().UTC().After(accessExp) {
		clearCookie(w, SessionCookieName, h.cfg.SecureCookie)
		writeAuthErr(w, http.StatusUnauthorized, "session expired")
		return
	}

	for _, id := range h.cfg.AdminUserIDs {
		if id == user.UserID {
			user.IsAdmin = true
			break
		}
	}
	if !user.IsAdmin && h.cfg.AdminChecker != nil {
		user.IsAdmin = h.cfg.AdminChecker(r.Context(), accessToken)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(SessionResponse{
		User:        user,
		AccessToken: accessToken,
		ExpiresAt:   accessExp,
	})
}

func (h *OAuthHandler) refreshSessionCoalesced(ctx context.Context, sessHash, refreshToken string) (string, time.Time, error) {
	h.refreshMu.Lock()
	if inflight, ok := h.refreshFlight[sessHash]; ok {
		h.refreshMu.Unlock()
		select {
		case <-inflight.done:
			return inflight.accessTok, inflight.expiresAt, inflight.err
		case <-ctx.Done():
			return "", time.Time{}, ctx.Err()
		}
	}
	call := &refreshCall{done: make(chan struct{})}
	h.refreshFlight[sessHash] = call
	h.refreshMu.Unlock()

	defer func() {
		close(call.done)
		h.refreshMu.Lock()
		delete(h.refreshFlight, sessHash)
		h.refreshMu.Unlock()
	}()

	// Detach from caller cancellation so a rotated refresh token is always persisted to PostgreSQL.
	bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tok, err := h.refreshToken(bgCtx, refreshToken)
	if err != nil {
		call.err = err
		return "", time.Time{}, err
	}
	exp := tok.expiresAt()
	if err := h.updateSessionTokens(bgCtx, sessHash, tok); err != nil {
		call.err = err
		return "", time.Time{}, err
	}

	call.accessTok = tok.AccessToken
	call.expiresAt = exp
	return call.accessTok, call.expiresAt, nil
}

func (h *OAuthHandler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		_, _ = h.db.Exec(r.Context(), `DELETE FROM auth_sessions WHERE session_hash = $1`, sha256Hex(c.Value))
	}
	clearCookie(w, SessionCookieName, h.cfg.SecureCookie)
	w.WriteHeader(http.StatusNoContent)
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

func (t tokenResponse) expiresAt() time.Time {
	sec := t.ExpiresIn
	if sec <= 0 {
		sec = 3600
	}
	return time.Now().UTC().Add(time.Duration(sec) * time.Second)
}

func (h *OAuthHandler) exchangeCode(ctx context.Context, code, verifier string) (tokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", h.cfg.RedirectURI)
	form.Set("code_verifier", verifier)
	return h.postToken(ctx, form)
}

func (h *OAuthHandler) refreshToken(ctx context.Context, refresh string) (tokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refresh)
	return h.postToken(ctx, form)
}

func (h *OAuthHandler) postToken(ctx context.Context, form url.Values) (tokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.cfg.InternalBaseURL+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(h.cfg.ClientID, h.cfg.ClientSecret)

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return tokenResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return tokenResponse{}, fmt.Errorf("oauth token status %d", resp.StatusCode)
	}
	var tok tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		return tokenResponse{}, err
	}
	if tok.AccessToken == "" {
		return tokenResponse{}, errors.New("empty access_token")
	}
	return tok, nil
}

func (h *OAuthHandler) fetchUserInfo(ctx context.Context, accessToken string) (UserProfile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.cfg.InternalBaseURL+"/oauth/userinfo", nil)
	if err != nil {
		return UserProfile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return UserProfile{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return UserProfile{}, fmt.Errorf("userinfo status %d", resp.StatusCode)
	}
	var raw struct {
		Sub               string `json:"sub"`
		PreferredUsername string `json:"preferred_username"`
		Name              string `json:"name"`
		Picture           string `json:"picture"`
		AvatarURL         string `json:"avatar_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return UserProfile{}, err
	}
	uid, err := uuid.Parse(raw.Sub)
	if err != nil {
		return UserProfile{}, err
	}
	display := strings.TrimSpace(raw.Name)
	if display == "" {
		display = raw.PreferredUsername
	}
	avatarURL := SanitizeAvatarURL(raw.AvatarURL)
	if avatarURL == "" {
		avatarURL = SanitizeAvatarURL(raw.Picture)
	}
	return UserProfile{
		UserID:      uid,
		Username:    raw.PreferredUsername,
		DisplayName: display,
		AvatarURL:   avatarURL,
		Status:      "active",
	}, nil
}

func (h *OAuthHandler) upsertUser(ctx context.Context, u UserProfile) error {
	_, err := h.db.Exec(ctx, `
		INSERT INTO users (user_id, username, display_name, avatar_url, status, updated_at)
		VALUES ($1, $2, $3, $4, 'active', NOW())
		ON CONFLICT (user_id) DO UPDATE
		SET username = EXCLUDED.username,
		    display_name = EXCLUDED.display_name,
		    avatar_url = COALESCE(NULLIF(EXCLUDED.avatar_url, ''), users.avatar_url),
		    status = 'active',
		    updated_at = NOW()
	`, u.UserID, u.Username, u.DisplayName, u.AvatarURL)
	return err
}

func SanitizeAvatarURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 2048 {
		return ""
	}
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
		return s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return s
}

func (h *OAuthHandler) saveSession(ctx context.Context, rawSession string, userID uuid.UUID, tok tokenResponse) error {
	accEnc, err := encryptAESGCM(h.encKey, tok.AccessToken)
	if err != nil {
		return err
	}
	refEnc := ""
	if tok.RefreshToken != "" {
		refEnc, err = encryptAESGCM(h.encKey, tok.RefreshToken)
		if err != nil {
			return err
		}
	}
	_, err = h.db.Exec(ctx, `
		INSERT INTO auth_sessions (session_hash, user_id, access_token_enc, refresh_token_enc, access_expires_at, session_expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, sha256Hex(rawSession), userID, accEnc, refEnc, tok.expiresAt(), time.Now().UTC().Add(SessionTTL))
	return err
}

func (h *OAuthHandler) updateSessionTokens(ctx context.Context, sessHash string, tok tokenResponse) error {
	accEnc, err := encryptAESGCM(h.encKey, tok.AccessToken)
	if err != nil {
		return err
	}
	if tok.RefreshToken != "" {
		refEnc, err := encryptAESGCM(h.encKey, tok.RefreshToken)
		if err != nil {
			return err
		}
		_, err = h.db.Exec(ctx, `
			UPDATE auth_sessions
			SET access_token_enc = $2, refresh_token_enc = $3, access_expires_at = $4, updated_at = NOW()
			WHERE session_hash = $1
		`, sessHash, accEnc, refEnc, tok.expiresAt())
		return err
	}
	_, err = h.db.Exec(ctx, `
		UPDATE auth_sessions
		SET access_token_enc = $2, access_expires_at = $3, updated_at = NOW()
		WHERE session_hash = $1
	`, sessHash, accEnc, tok.expiresAt())
	return err
}

func encryptAESGCM(key []byte, plaintext string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plaintext), nil)), nil
}

func decryptAESGCM(key []byte, encoded string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func randomURLToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func writeAuthErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func sanitizeNext(next string) string {
	next = strings.TrimSpace(next)
	if next == "" || len(next) > 2000 {
		return "/"
	}
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return "/"
	}
	if strings.ContainsAny(next, "\\\r\n\t\x00") {
		return "/"
	}
	u, err := url.Parse(next)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "/"
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == ".." {
			return "/"
		}
	}
	return next
}

func clearCookie(w http.ResponseWriter, name string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// RunCleanup periodically removes expired BFF sessions and aged consumed_events rows.
func (h *OAuthHandler) RunCleanup(ctx context.Context, interval time.Duration, logger *slog.Logger) {
	if interval <= 0 {
		interval = 6 * time.Hour
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			sessTag, err1 := h.db.Exec(runCtx, `DELETE FROM auth_sessions WHERE session_expires_at < NOW()`)
			evtTag, err2 := h.db.Exec(runCtx, `DELETE FROM consumed_events WHERE consumed_at < NOW() - INTERVAL '30 days'`)
			cancel()

			if err1 != nil || err2 != nil {
				if ctx.Err() == nil && logger != nil {
					logger.Error("periodic auth/events cleanup failed", "session_err", err1, "events_err", err2)
				}
				continue
			}
			if logger != nil && (sessTag.RowsAffected() > 0 || evtTag.RowsAffected() > 0) {
				logger.Info("periodic cleanup completed",
					"expired_sessions_deleted", sessTag.RowsAffected(),
					"consumed_events_deleted", evtTag.RowsAffected(),
				)
			}
		}
	}
}
