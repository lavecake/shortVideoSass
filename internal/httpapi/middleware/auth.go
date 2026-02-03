package middleware

import (
	"context"
	"net/http"
	"strings"

	"inspoflow/internal/auth"
	"inspoflow/internal/httpapi/response"
)

type ctxKey string

const userIDKey ctxKey = "user_id"

func UserIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(userIDKey).(string)
	return v, ok && v != ""
}

func WithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

func RequireAuth(jwtSigner *auth.JWTSigner, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r.Header.Get("Authorization"))
		if token == "" {
			response.Err(w, http.StatusUnauthorized, "unauthorized", "missing Authorization bearer token")
			return
		}

		claims, err := jwtSigner.Parse(token)
		if err != nil {
			response.Err(w, http.StatusUnauthorized, "unauthorized", "invalid token")
			return
		}
		if claims.UserID == "" {
			response.Err(w, http.StatusUnauthorized, "unauthorized", "invalid token claims")
			return
		}

		ctx := context.WithValue(r.Context(), userIDKey, claims.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(authz string) string {
	authz = strings.TrimSpace(authz)
	if authz == "" {
		return ""
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(authz, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(authz, prefix))
}
