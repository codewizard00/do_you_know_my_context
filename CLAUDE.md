# shared-context — Claude Code Instructions

## Project Overview

Go-based [MCP (Model Context Protocol)](https://modelcontextprotocol.io/) server that gives AI-powered IDEs (Cursor, Claude Code) a shared team memory. Engineering knowledge — debugging insights, architectural decisions, implementation patterns — is stored, semantically searched, and shared across the whole team.

**Module:** `github.com/shared-context/mcp-server`
**Go version:** 1.25
**Primary port:** 8080

---

## Documentation Map

| File | Purpose |
|------|---------|
| `docs/setup.md` | Local dev, Docker setup, environment variables |
| `docs/architecture.md` | System design, data flow, component responsibilities |
| `internal/config/README.md` | Config package — env vars and defaults |
| `internal/store/README.md` | Store layer — Postgres, Qdrant, Redis |
| `internal/mcp/README.md` | MCP server — tool handlers and transport |
| `internal/embedding/README.md` | Embedding client — OpenAI integration |
| `internal/ranking/README.md` | Ranking algorithm — similarity + recency scoring |
| `internal/middleware/README.md` | Auth middleware — API key validation |
| `internal/model/README.md` | Domain models — WorkContext, request/response types |
| `cmd/server/README.md` | Entry point — wiring and graceful shutdown |

---

## Key Conventions

### Code Style
- Standard Go idioms; no third-party frameworks beyond what's in `go.mod`
- Errors are wrapped with `fmt.Errorf("context: %w", err)` — always add context
- Structured logging via `log/slog` (JSON output in production)
- No global state; dependencies are injected via constructors

### Testing
```bash
go test ./... -v          # run all tests
go test ./internal/... -race  # with race detector
```
Tests live alongside source (`_test.go` files). External dependencies (Postgres, Qdrant, Redis) are not mocked — integration tests require running services.

### Running Locally
```bash
cp .env.example .env      # set OPENAI_API_KEY and API_KEYS
docker compose up -d      # starts all four containers
curl localhost:8080/healthz  # {"status":"healthy"}
```

### Adding a New MCP Tool
1. Define request/response types in `internal/model/context.go`
2. Implement handler in `internal/mcp/server.go`
3. Register the tool definition and route in `internal/mcp/protocol.go`
4. Add tests in `internal/mcp/server_test.go`

### Environment Variables
All config is env-driven. Never hardcode secrets. See `docs/setup.md` for the full variable reference and `internal/config/config.go` for defaults.

---

## MCP Tools Available

| Tool | Description |
|------|-------------|
| `store_work_context` | Persist engineering knowledge (stored in Postgres + Qdrant vector) |
| `retrieve_work_context` | Semantic search ranked by similarity + recency |
| `recent_changes` | List recently stored entries by time window (Redis-cached) |

---

## Commands

| Command | Description |
|---------|-------------|
| `/load-docs` | Load all 11 project documentation files into context |
| `/load-particular-docs <area>` | Load docs for one area + auto-discovered related packages (Go import graph, depth 1) |
| `/load-particular-docs <area> deep` | Same but expands 2 levels through the import graph |
| `/update-docs` | Scan all package READMEs against source code and fix any drift |

Available areas: `store`, `mcp`, `config`, `model`, `embedding`, `ranking`, `middleware`, `server`, `architecture`, `setup`, `claude`

---

## Architecture Summary

```
IDE (Cursor / Claude Code)
        │  JSON-RPC 2.0 over HTTP / SSE
        ▼
  MCP Server (:8080)
   ├── /mcp       Streamable HTTP (recommended)
   ├── /sse       Legacy SSE
   ├── /message   Legacy SSE message post
   └── /healthz   Health check (no auth)
        │
  ┌─────┼──────────────┐
  ▼     ▼              ▼
Postgres  Qdrant     Redis
(storage) (vectors)  (cache, optional)
```

Ranking formula: `score = 0.7 × cosine_similarity + 0.3 × recency`
Recency decay: exponential with 7-day half-life.

---

## Before You Start Coding

1. Run `retrieve_work_context` to check if someone already solved the problem.
2. Read the relevant `README.md` in the package you're modifying.
3. Check `recent_changes` to see what the team has been working on.

## After You Finish Coding

1. Run `store_work_context` to save key decisions, gotchas, or patterns.
2. Update the relevant package `README.md` if behaviour changed.
3. Run tests: `go test ./...`
