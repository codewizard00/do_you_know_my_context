package middleware

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
)

// APIKeyAuth validates requests against a set of allowed API keys.
// Keys are expected in the Authorization header as "Bearer <key>".
func APIKeyAuth(validKeys []string, logger *slog.Logger) func(http.Handler) http.Handler {
	keySet := make(map[string]struct{}, len(validKeys))
	for _, k := range validKeys {
		keySet[k] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Allow health checks and OAuth discovery without auth
			if r.URL.Path == "/healthz" || strings.HasPrefix(r.URL.Path, "/.well-known/") {
				next.ServeHTTP(w, r)
				return
			}

			auth := r.Header.Get("Authorization")
			if auth == "" {
				logger.Warn("request missing Authorization header",
					"remote_addr", r.RemoteAddr,
					"path", r.URL.Path,
				)
				http.Error(w, `{"error": "unauthorized: missing Authorization header"}`, http.StatusUnauthorized)
				return
			}

			key := strings.TrimPrefix(auth, "Bearer ")
			if key == auth {
				// No "Bearer " prefix found
				logger.Warn("malformed Authorization header",
					"remote_addr", r.RemoteAddr,
				)
				http.Error(w, `{"error": "unauthorized: expected Bearer token"}`, http.StatusUnauthorized)
				return
			}

			if !isValidKey(key, keySet) {
				logger.Warn("invalid API key",
					"remote_addr", r.RemoteAddr,
				)
				http.Error(w, `{"error": "unauthorized: invalid API key"}`, http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// isValidKey checks the provided key against the set using constant-time comparison.
func isValidKey(key string, validKeys map[string]struct{}) bool {
	for valid := range validKeys {
		if subtle.ConstantTimeCompare([]byte(key), []byte(valid)) == 1 {
			return true
		}
	}
	return false
}
