package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/reqctx"
)

func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				requestID, _ := reqctx.RequestIDFromContext(r.Context())
				slog.Error(
					"http panic recovered",
					"request_id", requestID,
					"method", r.Method,
					"path", r.URL.Path,
					"panic", rec,
					"stack", string(debug.Stack()),
				)
				response.Err(w, http.StatusInternalServerError, "internal_error", "internal server error")
			}
		}()

		next.ServeHTTP(w, r)
	})
}

