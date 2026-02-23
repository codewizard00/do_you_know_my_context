# cmd/server

Entry point for the MCP server binary.

## Responsibilities

- Loads config via `internal/config`
- Initialises all dependencies in order: Postgres → Qdrant → Redis (optional) → embedding client
- Wires them into `mcp.NewServer` and `mcp.NewTransport`
- Registers HTTP routes and applies auth middleware
- Starts the HTTP server and handles graceful shutdown on `SIGINT`/`SIGTERM`

## Key Files

| File | Purpose |
|------|---------|
| `main.go` | `main()` + `run()` wiring; `/healthz` handler |

## Health Check

`GET /healthz` — pings Postgres and Qdrant. Returns `{"status":"healthy"}` or `{"status":"unhealthy","error":"<component>"}`.

## Shutdown Sequence

1. OS signal received (`SIGINT` / `SIGTERM`)
2. `http.Server.Shutdown` with `SERVER_SHUTDOWN_TIMEOUT` (default 10 s)
3. Deferred `pg.Close()` and `cache.Close()` run
