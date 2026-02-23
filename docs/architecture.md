# Architecture

## System Overview

shared-context is a Go HTTP server that implements the [Model Context Protocol (MCP)](https://modelcontextprotocol.io/). It gives AI-powered IDEs a shared team memory by storing engineering knowledge in a hybrid storage layer (relational + vector + cache) and exposing three MCP tools.

```
┌──────────────────────────────────┐
│     IDE (Cursor / Claude Code)   │
│         MCP Client               │
└────────────────┬─────────────────┘
                 │  JSON-RPC 2.0
                 │  Streamable HTTP / SSE
                 ▼
┌──────────────────────────────────┐
│         MCP Server (:8080)       │
│  ┌─────────────────────────┐     │
│  │  Auth Middleware         │     │
│  │  (Bearer token)          │     │
│  └────────────┬────────────┘     │
│  ┌────────────▼────────────┐     │
│  │  Transport Layer         │     │
│  │  /mcp  /sse  /message    │     │
│  │  /healthz                │     │
│  └────────────┬────────────┘     │
│  ┌────────────▼────────────┐     │
│  │  Tool Handlers           │     │
│  │  store / retrieve /      │     │
│  │  recent_changes          │     │
│  └────────────┬────────────┘     │
└───────────────┼──────────────────┘
                │
    ┌───────────┼───────────┐
    ▼           ▼           ▼
┌───────┐  ┌───────┐  ┌─────────┐
│Postgres│  │Qdrant │  │  Redis  │
│Storage │  │Vectors│  │  Cache  │
│        │  │(1536d)│  │(optional│
└───────┘  └───────┘  └─────────┘
```

---

## Component Responsibilities

### `cmd/server` — Entry Point
- Wires all dependencies (config → stores → embedder → MCP server → HTTP server)
- Handles OS signals for graceful shutdown
- Owns the `/healthz` handler

### `internal/config` — Configuration
- Loads all settings from environment variables
- Provides typed config structs with sensible defaults
- Validates required fields at startup (fails fast)
- See: `internal/config/config.go`

### `internal/mcp` — MCP Protocol + Tool Handlers
Two files with distinct responsibilities:

**`protocol.go`** — Transport layer
- Implements JSON-RPC 2.0 message framing
- Supports two transports:
  - **Streamable HTTP** (`/mcp`) — recommended, bidirectional
  - **Legacy SSE** (`/sse` + `/message`) — for older clients
- Manages MCP lifecycle: `initialize`, `tools/list`, `tools/call`
- Routes `tools/call` dispatch to the correct handler

**`server.go`** — Tool handlers
- `HandleStoreWorkContext` — validates input, stores in Postgres, generates embedding, stores vector in Qdrant, invalidates Redis cache
- `HandleRetrieveWorkContext` — embeds query, searches Qdrant, fetches full records from Postgres, re-ranks, returns top-N
- `HandleRecentChanges` — checks Redis cache first, falls back to Postgres query, populates cache

### `internal/store` — Storage Layer

**`postgres.go`**
- CRUD operations on the `work_context` table
- `Insert`, `GetByIDs`, `GetRecent` methods
- Uses `lib/pq` driver; connection pool via `database/sql`

**`qdrant.go`**
- Vector upsert and cosine-similarity search via Qdrant REST API
- `EnsureCollection` creates the collection if it doesn't exist
- `Upsert` stores a 1536-dimension vector with metadata payload
- `Search` returns IDs and similarity scores, with optional tag filtering

**`redis.go`**
- Optional LRU-style cache for `recent_changes` results
- `GetRecentChanges` / `SetRecentChanges` / `InvalidateRecentChanges`
- If Redis is unavailable, the server runs without it (non-fatal)

### `internal/embedding` — Embedding Client
- Wraps the OpenAI Embeddings API (`text-embedding-3-small` by default)
- `Generate(ctx, text) ([]float64, error)` — returns a 1536-dimension vector
- `BuildSearchText` concatenates summary + details + tags for richer embeddings

### `internal/ranking` — Ranking Algorithm
Combines vector similarity with recency using a weighted score:

```
score = 0.7 × cosine_similarity + 0.3 × recency
recency = exp(-age_days × ln2 / 7)   // 7-day half-life
```

`Rank(vectorResults, pgContexts)` merges Qdrant scores with Postgres records and returns them sorted descending.

### `internal/middleware` — Auth
- `APIKeyAuth` middleware validates the `Authorization: Bearer <token>` header
- Uses `crypto/subtle.ConstantTimeCompare` to prevent timing attacks
- Multiple API keys supported (comma-separated `API_KEYS`)
- Exempts `/healthz` and `/.well-known/*`

### `internal/model` — Domain Types
- `WorkContext` — the core entity stored and retrieved
- `StoreRequest` / `RetrieveRequest` / `RecentChangesRequest` — validated input types
- Validation logic lives on request types (not scattered through handlers)

---

## Data Flow

### Store (`store_work_context`)

```
Client → MCP handler
  → Validate StoreRequest
  → Insert into Postgres (row with UUID, author, summary, details, tags, files, created_at)
  → Build search text (summary + details + tags)
  → OpenAI: generate 1536-d embedding vector
  → Qdrant: upsert vector with {author, tags, created_at} payload
  → Redis: invalidate recent-changes cache
  → Return {id, status}
```

### Retrieve (`retrieve_work_context`)

```
Client → MCP handler
  → Validate RetrieveRequest (query, optional tags, limit)
  → OpenAI: embed the query string
  → Qdrant: cosine search (fetch 2× limit, filter by tags if provided)
  → Postgres: GetByIDs for full records
  → ranking.Rank: merge similarity scores with recency
  → Trim to requested limit
  → Return [{id, author, summary, details, tags, files, created_at, score}, ...]
```

### Recent Changes (`recent_changes`)

```
Client → MCP handler
  → Validate time_range (last_hour | last_24_hours | last_7_days | last_30_days)
  → Redis: check cache → return if hit
  → Postgres: GetRecent(since, limit=50)
  → Redis: populate cache
  → Return [{...}, ...]
```

---

## Database Schema

```sql
CREATE TABLE work_context (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    author     TEXT        NOT NULL,
    summary    TEXT        NOT NULL,
    details    TEXT        NOT NULL,
    tags       JSONB       NOT NULL DEFAULT '[]'::jsonb,
    files      JSONB       NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_work_context_created_at ON work_context (created_at DESC);
CREATE INDEX idx_work_context_tags       ON work_context USING GIN (tags);
CREATE INDEX idx_work_context_author     ON work_context (author);
```

Migration file: `migrations/001_create_work_context.sql`

---

## HTTP Endpoints

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `POST` | `/mcp` | Yes | Streamable HTTP — recommended MCP transport |
| `GET` | `/mcp` | Yes | SSE stream for server-initiated messages |
| `DELETE` | `/mcp` | Yes | Session termination |
| `GET` | `/sse` | Yes | Legacy SSE transport |
| `POST` | `/message` | Yes | Legacy SSE message post (`?sessionId=...`) |
| `GET` | `/healthz` | No | Liveness + readiness (checks Postgres + Qdrant) |

---

## Security Model

- All endpoints except `/healthz` require `Authorization: Bearer <token>`
- Constant-time comparison prevents timing-based key enumeration
- Multiple API keys allow per-user/per-service token rotation
- Docker image runs as non-root `app` user
- No secrets in source code — all config is environment-driven

---

## Key Design Decisions

| Decision | Rationale |
|----------|-----------|
| Hybrid Postgres + Qdrant | Postgres gives reliable CRUD and recency queries; Qdrant provides fast approximate nearest-neighbor search. Keeping them separate avoids a single point of failure. |
| Redis optional | Cache provides a significant speedup for `recent_changes` but is not on the critical path. Teams without Redis still get full functionality. |
| Weighted ranking (0.7/0.3) | Pure vector similarity can surface old but highly similar entries. Recency bias ensures recent knowledge is prioritised without completely hiding older relevant entries. |
| 7-day half-life | Engineering knowledge decays faster than, say, documentation. A week-old debug finding is still relevant; a month-old one may be outdated. |
| Streamable HTTP preferred over SSE | The MCP spec recommends Streamable HTTP as the modern transport. Legacy SSE is kept for backward compatibility with older clients. |
| No ORM | The store layer uses raw SQL (`lib/pq`). The schema is simple enough that an ORM adds more complexity than it removes. |
