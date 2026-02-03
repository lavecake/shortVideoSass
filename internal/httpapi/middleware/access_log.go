package middleware

import (
	"bytes"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const accessLogBodyLimit = 4096

func AccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := newResponseRecorder(w, accessLogBodyLimit)
		next.ServeHTTP(rec, r)

		took := time.Since(start)
		status := rec.Status()
		requestID := strings.TrimSpace(rec.Header().Get(requestIDHeader))
		if requestID == "" {
			requestID = strings.TrimSpace(r.Header.Get(requestIDHeader))
		}

		userID, _ := UserIDFromContext(r.Context())

		fields := []any{
			"request_id", requestID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"bytes", rec.Bytes(),
			"took_ms", took.Milliseconds(),
			"remote_ip", clientIP(r),
		}
		if userID != "" {
			fields = append(fields, "user_id", userID)
		}
		if ua := strings.TrimSpace(r.UserAgent()); ua != "" {
			fields = append(fields, "user_agent", truncate(ua, 160))
		}

		if code, msg, ok := extractEnvelopeCodeMessage(rec.PeekBody()); ok {
			fields = append(fields, "app_code", code, "app_message", truncate(msg, 200))
			if code != 0 {
				slog.Warn("http request", fields...)
				return
			}
		}

		slog.Info("http request", fields...)
	})
}

func clientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		ipStr := strings.TrimSpace(parts[0])
		if ip := net.ParseIP(ipStr); ip != nil {
			return ipStr
		}
		return ""
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && net.ParseIP(host) != nil {
		return host
	}
	if net.ParseIP(strings.TrimSpace(r.RemoteAddr)) != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return ""
}

func truncate(s string, n int) string {
	if n <= 0 || s == "" {
		return ""
	}
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	return string(rs[:n])
}

func extractEnvelopeCodeMessage(b []byte) (code int, message string, ok bool) {
	if len(b) == 0 {
		return 0, "", false
	}
	// Look only at the beginning; Envelope is `{code,message,data}` and is encoded in order.
	if len(b) > 1024 {
		b = b[:1024]
	}
	codeKey := []byte(`"code":`)
	i := bytes.Index(b, codeKey)
	if i < 0 {
		return 0, "", false
	}
	i += len(codeKey)
	for i < len(b) && (b[i] == ' ' || b[i] == '\n' || b[i] == '\t' || b[i] == '\r') {
		i++
	}
	j := i
	for j < len(b) && (b[j] == '-' || (b[j] >= '0' && b[j] <= '9')) {
		j++
	}
	if j == i {
		return 0, "", false
	}
	n, err := strconv.Atoi(string(b[i:j]))
	if err != nil {
		return 0, "", false
	}

	msgKey := []byte(`"message":`)
	k := bytes.Index(b, msgKey)
	if k < 0 {
		return n, "", true
	}
	k += len(msgKey)
	for k < len(b) && (b[k] == ' ' || b[k] == '\n' || b[k] == '\t' || b[k] == '\r') {
		k++
	}
	if k >= len(b) || b[k] != '"' {
		return n, "", true
	}
	k++
	end := bytes.IndexByte(b[k:], '"')
	if end < 0 {
		return n, "", true
	}
	return n, string(b[k : k+end]), true
}

