package middleware

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestAPIKeyAuth(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	validKeys := []string{"key-1", "key-2"}

	handler := APIKeyAuth(validKeys, logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))

	tests := []struct {
		name       string
		path       string
		authHeader string
		wantCode   int
	}{
		{
			name:       "valid key 1",
			path:       "/sse",
			authHeader: "Bearer key-1",
			wantCode:   http.StatusOK,
		},
		{
			name:       "valid key 2",
			path:       "/message",
			authHeader: "Bearer key-2",
			wantCode:   http.StatusOK,
		},
		{
			name:       "invalid key",
			path:       "/sse",
			authHeader: "Bearer wrong-key",
			wantCode:   http.StatusUnauthorized,
		},
		{
			name:       "missing auth header",
			path:       "/sse",
			authHeader: "",
			wantCode:   http.StatusUnauthorized,
		},
		{
			name:       "malformed auth header",
			path:       "/sse",
			authHeader: "Basic abc123",
			wantCode:   http.StatusUnauthorized,
		},
		{
			name:       "health check bypasses auth",
			path:       "/healthz",
			authHeader: "",
			wantCode:   http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}

			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != tt.wantCode {
				t.Errorf("status = %d, want %d, body: %s", rr.Code, tt.wantCode, rr.Body.String())
			}
		})
	}
}

func TestIsValidKey_ConstantTime(t *testing.T) {
	keys := map[string]struct{}{
		"secret-key-1": {},
		"secret-key-2": {},
	}

	if !isValidKey("secret-key-1", keys) {
		t.Error("expected valid key to pass")
	}
	if isValidKey("wrong-key", keys) {
		t.Error("expected invalid key to fail")
	}
	if isValidKey("secret-key-", keys) {
		t.Error("expected partial key to fail")
	}
	if isValidKey("secret-key-1 ", keys) {
		t.Error("expected key with trailing space to fail")
	}
}
