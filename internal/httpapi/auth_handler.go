package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"xamt-server/internal/auth"
	"xamt-server/internal/domain"
	"xamt-server/internal/ws"
)

type AuthHandler struct {
	pool *pgxpool.Pool
	oidc *auth.MglOIDCService
	hub  *ws.Hub
}

func NewAuthHandler(pool *pgxpool.Pool, oidcSvc *auth.MglOIDCService, hub *ws.Hub) *AuthHandler {
	return &AuthHandler{pool: pool, oidc: oidcSvc, hub: hub}
}

// POST /api/v1/auth/mgl/url
func (h *AuthHandler) MglURL(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RedirectURI string `json:"redirect_uri"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&body)

	urlStr, state, expiresAt, err := h.oidc.AuthorizeURL(r.Context(), body.RedirectURI)
	if err != nil {
		log.Printf("auth: mgl/url failed redirect_uri=%q err=%v", body.RedirectURI, err)
		switch {
		case errors.Is(err, auth.ErrMglIDDisabled):
			WriteError(w, http.StatusServiceUnavailable, "mgl_id_disabled", nil)
		case errors.Is(err, auth.ErrInvalidRedirectURI):
			WriteError(w, http.StatusUnprocessableEntity, "invalid_redirect_uri", nil)
		default:
			WriteError(w, http.StatusServiceUnavailable, "mgl_id_unavailable", nil)
		}
		return
	}

	WriteOK(w, http.StatusOK, map[string]any{
		"url":        urlStr,
		"state":      state,
		"expires_at": expiresAt.Format(time.RFC3339),
	})
}

// POST /api/v1/auth/mgl/callback
func (h *AuthHandler) MglCallback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code  string `json:"code"`
		State string `json:"state"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&body); err != nil {
		WriteError(w, http.StatusBadRequest, "missing_code_or_state", nil)
		return
	}
	body.Code = strings.TrimSpace(body.Code)
	body.State = strings.TrimSpace(body.State)
	if body.Code == "" || body.State == "" {
		WriteError(w, http.StatusBadRequest, "missing_code_or_state", nil)
		return
	}

	token, user, _, err := h.oidc.CompleteLogin(r.Context(), body.Code, body.State)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrMglIDDisabled):
			WriteError(w, http.StatusServiceUnavailable, "mgl_id_disabled", nil)
		case errors.Is(err, auth.ErrOIDCExpired):
			WriteError(w, http.StatusGone, "oidc_transaction_expired", nil)
		case errors.Is(err, auth.ErrInvalidOIDCState):
			WriteError(w, http.StatusBadRequest, "invalid_oidc_state", nil)
		default:
			WriteError(w, http.StatusUnauthorized, "mgl_login_failed", nil)
		}
		return
	}

	WriteOK(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  user,
	})
}

// GET /auth/mgl/callback — OIDC browser landing (SPA bridge, matches Phoenix).
// Exchanges code/state, then redirects to the allow-listed SPA URL with ?token=.
func (h *AuthHandler) MglBrowserCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if errCode := strings.TrimSpace(q.Get("error")); errCode != "" {
		http.Error(w, "mgl_id_oauth_error: "+errCode, http.StatusBadRequest)
		return
	}

	code := strings.TrimSpace(q.Get("code"))
	state := strings.TrimSpace(q.Get("state"))
	if code == "" || state == "" {
		http.Error(w, "missing_code_or_state", http.StatusBadRequest)
		return
	}

	token, _, spaURI, err := h.oidc.CompleteLogin(r.Context(), code, state)
	if err != nil {
		if spaURI != "" && h.oidc.IsAllowedRedirectURI(spaURI) {
			http.Redirect(w, r, appendQuery(spaURI, map[string]string{
				"error": "mgl_login_failed",
			}), http.StatusFound)
			return
		}
		http.Error(w, "mgl_login_failed", http.StatusUnauthorized)
		return
	}

	if spaURI == "" || !h.oidc.IsAllowedRedirectURI(spaURI) {
		http.Error(w, "invalid_spa_redirect", http.StatusBadRequest)
		return
	}

	http.Redirect(w, r, appendQuery(spaURI, map[string]string{"token": token}), http.StatusFound)
}

func appendQuery(rawURL string, params map[string]string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// PATCH /api/v1/me/profile
func (h *AuthHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	sess := CurrentSession(r)

	var raw map[string]json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&raw); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", nil)
		return
	}

	displayName := sess.User.DisplayName
	bio := sess.Bio
	avatar := sess.User.Avatar
	statusEmoji := sess.User.StatusEmoji
	statusText := sess.User.StatusText
	statusChanged := false

	if v, ok := raw["display_name"]; ok {
		var s string
		if json.Unmarshal(v, &s) == nil {
			s = strings.TrimSpace(s)
			if len([]rune(s)) > 60 {
				WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"display_name": {"too long"}})
				return
			}
			displayName = s
		}
	}
	if v, ok := raw["bio"]; ok {
		var s *string
		if json.Unmarshal(v, &s) == nil {
			if s != nil && len([]rune(*s)) > 500 {
				WriteError(w, http.StatusUnprocessableEntity, "validation_failed", map[string][]string{"bio": {"too long"}})
				return
			}
			bio = s
		}
	}
	if v, ok := raw["avatar"]; ok {
		var s *string
		if json.Unmarshal(v, &s) == nil {
			if s != nil && *s != "" && !strings.HasPrefix(*s, "/uploads/") {
				WriteError(w, http.StatusUnprocessableEntity, "invalid_avatar_path", nil)
				return
			}
			avatar = s
		}
	}
	if v, ok := raw["status_emoji"]; ok {
		var s *string
		if json.Unmarshal(v, &s) == nil {
			statusEmoji = s
			statusChanged = true
		}
	}
	if v, ok := raw["status_text"]; ok {
		var s *string
		if json.Unmarshal(v, &s) == nil {
			statusText = s
			statusChanged = true
		}
	}

	var updated domain.UserDTO
	var updatedBio *string
	err := h.pool.QueryRow(r.Context(), `
		UPDATE users
		SET display_name = $2,
		    bio = $3,
		    avatar = $4,
		    status_emoji = $5,
		    status_text = $6,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, username, COALESCE(display_name, ''), avatar, bio,
		          status_emoji, status_text, global_role, is_bot
	`, sess.User.ID, displayName, bio, avatar, statusEmoji, statusText).Scan(
		&updated.ID, &updated.Username, &updated.DisplayName, &updated.Avatar,
		&updatedBio, &updated.StatusEmoji, &updated.StatusText, &updated.GlobalRole, &updated.IsBot,
	)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "update_failed", nil)
		return
	}
	updated.DisplayName = updated.EffectiveDisplayName()

	if statusChanged {
		h.hub.BroadcastEvent("user:"+updated.ID, "status.changed", map[string]any{
			"user_id": updated.ID,
			"emoji":   updated.StatusEmoji,
			"text":    updated.StatusText,
		})
	}

	WriteOK(w, http.StatusOK, map[string]any{
		"user": updated,
		"bio":  updatedBio,
	})
}
