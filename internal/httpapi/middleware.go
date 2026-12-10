package httpapi

import (
	"context"
	"net/http"
	"strings"

	"xamt-server/internal/auth"
)

type ctxKey string

const (
	sessionCtxKey  ctxKey = "xamt_session"
	rawTokenCtxKey ctxKey = "xamt_raw_token"
)

func RequireAuth(tokens *auth.TokenStore, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			WriteError(w, http.StatusUnauthorized, "unauthorized", nil)
			return
		}
		rawToken := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		sess, err := tokens.VerifyAPIToken(r.Context(), rawToken)
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "unauthorized", nil)
			return
		}

		ctx := context.WithValue(r.Context(), sessionCtxKey, sess)
		ctx = context.WithValue(ctx, rawTokenCtxKey, rawToken)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func CurrentSession(r *http.Request) *auth.VerifiedSession {
	sess, _ := r.Context().Value(sessionCtxKey).(*auth.VerifiedSession)
	return sess
}

func CurrentRawToken(r *http.Request) string {
	tok, _ := r.Context().Value(rawTokenCtxKey).(string)
	return tok
}
