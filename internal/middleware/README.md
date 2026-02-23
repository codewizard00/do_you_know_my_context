# internal/middleware

HTTP middleware for the MCP server.

## APIKeyAuth

```go
handler := middleware.APIKeyAuth(apiKeys, logger)(next)
```

Validates the `Authorization: Bearer <token>` header on every incoming request.

**Exempt paths** (no auth required):
- `GET /healthz`
- `GET /.well-known/*`

**Security properties:**
- Uses `crypto/subtle.ConstantTimeCompare` — prevents timing-based key enumeration
- Multiple API keys accepted (iterate and check all)
- Returns `401 Unauthorized` on missing or invalid token
- Logs rejected requests at `WARN` level with the remote address (not the token)

## Adding New Middleware

Add new middleware files to this package and apply them in `cmd/server/main.go` by wrapping the mux:
```go
handler := middleware.NewMiddleware(opts)(existingHandler)
```
