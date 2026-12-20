package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const maxIntrospectCacheEntries = 10000

type userCtxKey struct{}
type adminCtxKey struct{}

type cachedToken struct {
	UserID    uuid.UUID
	IsAdmin   bool
	ExpiresAt time.Time
}

type Verifier struct {
	baseURL      string
	clientID     string
	clientSecret string
	cacheTTL     time.Duration
	adminIDs     map[uuid.UUID]struct{}
	httpClient   *http.Client

	mu    sync.Mutex
	cache map[string]cachedToken
}

func NewVerifier(baseURL, clientID, clientSecret string, cacheTTL time.Duration, adminUserIDs []uuid.UUID) *Verifier {
	if cacheTTL <= 0 {
		cacheTTL = 30 * time.Second
	}
	admins := make(map[uuid.UUID]struct{}, len(adminUserIDs))
	for _, id := range adminUserIDs {
		if id != uuid.Nil {
			admins[id] = struct{}{}
		}
	}
	return &Verifier{
		baseURL:      strings.TrimRight(baseURL, "/"),
		clientID:     clientID,
		clientSecret: clientSecret,
		cacheTTL:     cacheTTL,
		adminIDs:     admins,
		httpClient:   &http.Client{Timeout: 5 * time.Second},
		cache:        make(map[string]cachedToken),
	}
}

func (v *Verifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(raw, "Bearer ") {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		tok := strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
		if tok == "" {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}

		uid, isAdmin, err := v.verify(r.Context(), tok)
		if err != nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), userCtxKey{}, uid)
		ctx = context.WithValue(ctx, adminCtxKey{}, isAdmin)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userCtxKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

func IsAdminFromContext(ctx context.Context) bool {
	isAdmin, _ := ctx.Value(adminCtxKey{}).(bool)
	return isAdmin
}

func (v *Verifier) InvalidateUser(userID uuid.UUID) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for k, entry := range v.cache {
		if entry.UserID == userID {
			delete(v.cache, k)
		}
	}
}

func (v *Verifier) verify(ctx context.Context, rawToken string) (uuid.UUID, bool, error) {
	key := sha256Hex(rawToken)
	now := time.Now().UTC()

	v.mu.Lock()
	if entry, ok := v.cache[key]; ok {
		if now.Before(entry.ExpiresAt) {
			v.mu.Unlock()
			return entry.UserID, entry.IsAdmin, nil
		}
		delete(v.cache, key)
	}
	v.mu.Unlock()

	form := url.Values{}
	form.Set("token", rawToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.baseURL+"/oauth/introspect", strings.NewReader(form.Encode()))
	if err != nil {
		return uuid.Nil, false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(v.clientID, v.clientSecret)

	resp, err := v.httpClient.Do(req)
	if err != nil {
		return uuid.Nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return uuid.Nil, false, http.ErrNoCookie
	}

	var payload struct {
		Active bool     `json:"active"`
		Sub    string   `json:"sub"`
		Exp    int64    `json:"exp"`
		Role   string   `json:"role"`
		Roles  []string `json:"roles"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil || !payload.Active {
		return uuid.Nil, false, http.ErrNoCookie
	}
	uid, err := uuid.Parse(payload.Sub)
	if err != nil {
		return uuid.Nil, false, err
	}

	_, isAdmin := v.adminIDs[uid]
	if !isAdmin {
		isAdmin = hasAdminRole(payload.Role, payload.Roles)
	}

	exp := now.Add(v.cacheTTL)
	if payload.Exp > 0 {
		tExp := time.Unix(payload.Exp, 0).UTC()
		if tExp.Before(exp) {
			exp = tExp
		}
	}
	if exp.After(now) {
		v.mu.Lock()
		if len(v.cache) >= maxIntrospectCacheEntries {
			for k, entry := range v.cache {
				if !now.Before(entry.ExpiresAt) {
					delete(v.cache, k)
				}
			}
			if len(v.cache) >= maxIntrospectCacheEntries {
				clear(v.cache)
			}
		}
		v.cache[key] = cachedToken{UserID: uid, IsAdmin: isAdmin, ExpiresAt: exp}
		v.mu.Unlock()
	}
	return uid, isAdmin, nil
}

func hasAdminRole(role string, roles []string) bool {
	check := func(r string) bool {
		switch strings.ToLower(strings.TrimSpace(r)) {
		case "admin", "super_admin", "platform_admin":
			return true
		default:
			return false
		}
	}
	if check(role) {
		return true
	}
	for _, r := range roles {
		if check(r) {
			return true
		}
	}
	return false
}
