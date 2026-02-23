# shared-context

Collective memory for engineering teams. A Go-based [MCP](https://modelcontextprotocol.io/) server that lets Cursor and other AI-powered IDEs store, search, and share structured engineering knowledge — so debugging insights, architectural decisions, and implementation patterns are never lost.

## Quick Start

```bash
# 1. Clone and configure
cp .env.example .env
# Set OPENAI_API_KEY and API_KEYS in .env

# 2. Launch everything
docker compose up -d

# 3. Confirm it's running
curl http://localhost:8080/healthz
# → {"status":"healthy"}
```

Then add to your `.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "shared-context": {
      "url": "http://localhost:8080/mcp",
      "headers": {
        "Authorization": "Bearer your-secret-api-key"
      }
    }
  }
}
```

Restart Cursor. The three tools (`store_work_context`, `retrieve_work_context`, `recent_changes`) are now available to the agent.

---

## How It Works

```
┌──────────────┐                            ┌──────────────────┐
│  Cursor/IDE  │  ◄── JSON-RPC 2.0 ───►    │   MCP Server     │
│   (Client)   │   Streamable HTTP / SSE    │   (Go, :8080)    │
└──────────────┘                            └────────┬─────────┘
                                                     │
                                     ┌───────────────┼───────────────┐
                                     │               │               │
                               ┌─────▼─────┐  ┌─────▼─────┐  ┌─────▼─────┐
                               │ PostgreSQL │  │  Qdrant   │  │   Redis   │
                               │  Storage   │  │  Vectors  │  │   Cache   │
                               └───────────┘  └───────────┘  └───────────┘
```

1. **Store** — When context is stored, a row goes into Postgres and an OpenAI embedding is saved in Qdrant for semantic search.
2. **Retrieve** — A natural-language query is embedded and matched against Qdrant vectors. Results are fetched from Postgres and ranked by similarity + recency.
3. **Cache** — Recent-changes queries are cached in Redis. The cache is invalidated on every new store. Redis is optional; the server runs fine without it.

---

## MCP Tools

### `store_work_context`

Persist engineering knowledge for the whole team.

| Parameter   | Type       | Required | Description                                        |
|-------------|------------|----------|----------------------------------------------------|
| `author`    | `string`   | yes      | Who is storing this (name or identifier)           |
| `summary`   | `string`   | yes      | One-line summary of the knowledge                  |
| `details`   | `string`   | yes      | Full description — code snippets, steps, context   |
| `tags`      | `string[]` | yes      | Categorization tags (e.g. `debugging`, `postgres`) |
| `files`     | `string[]` | no       | Related file paths                                 |
| `timestamp` | `string`   | no       | RFC 3339 timestamp; defaults to `now()`            |

### `retrieve_work_context`

Semantic search over stored knowledge, ranked by relevance and recency.

| Parameter | Type       | Required | Description                           |
|-----------|------------|----------|---------------------------------------|
| `query`   | `string`   | yes      | Natural-language search query         |
| `tags`    | `string[]` | no       | Filter results to entries with these tags |
| `limit`   | `number`   | no       | Max results (default 10, max 50)      |

### `recent_changes`

List recently stored entries by time window.

| Parameter    | Type     | Required | Description                                                     |
|--------------|----------|----------|-----------------------------------------------------------------|
| `time_range` | `string` | yes      | One of `last_hour`, `last_24_hours`, `last_7_days`, `last_30_days` |

---

## Ranking

`retrieve_work_context` results are scored with a weighted blend of vector similarity and recency:

```
score = 0.7 * cosine_similarity + 0.3 * recency
```

Recency uses exponential decay with a **7-day half-life**:

```
recency = exp(-age_days * ln2 / 7)
```

| Age      | Recency |
|----------|---------|
| Now      | 1.00    |
| 1 day    | 0.91    |
| 3 days   | 0.74    |
| 7 days   | 0.50    |
| 14 days  | 0.25    |
| 30 days  | 0.05    |

Recent context is prioritized, but highly relevant older entries still surface.

---

## HTTP Endpoints

| Method   | Path       | Auth | Description                                      |
|----------|------------|------|--------------------------------------------------|
| `POST`   | `/mcp`     | Yes  | **Streamable HTTP** — recommended MCP transport  |
| `GET`    | `/mcp`     | Yes  | SSE stream for server-initiated messages         |
| `DELETE` | `/mcp`     | Yes  | Session termination                              |
| `GET`    | `/sse`     | Yes  | Legacy SSE transport (opens event stream)        |
| `POST`   | `/message` | Yes  | Legacy SSE message posting (`?sessionId=...`)    |
| `GET`    | `/healthz` | No   | Health check — verifies Postgres + Qdrant        |

The **Streamable HTTP** transport (`/mcp`) is the recommended approach. The legacy SSE transport (`/sse` + `/message`) is still supported for older clients.

---

## Setup

### Prerequisites

- **Docker & Docker Compose** (for containerised deployment)
- **Go 1.25+** (only needed for local development outside Docker)
- **OpenAI API key** (for generating text embeddings)

### 1. Configure environment

```bash
cp .env.example .env
```

Edit `.env` and set the two required values:

```bash
OPENAI_API_KEY=sk-your-openai-key
API_KEYS=your-secret-api-key
```

### 2. Start services

```bash
docker compose up -d
```

This brings up four containers:

| Service        | Host Port | Image                    |
|----------------|-----------|--------------------------|
| **MCP Server** | `8080`    | Built from `Dockerfile`  |
| **PostgreSQL** | `5432`    | `postgres:16-alpine`     |
| **Qdrant**     | `6333`, `6334` | `qdrant/qdrant:v1.9.7` |
| **Redis**      | `6380`    | `redis:7-alpine`         |

Postgres migrations run automatically on first start (mounted via `docker-entrypoint-initdb.d`). The MCP server waits for all dependencies to be healthy before starting.

### 3. Verify

```bash
curl http://localhost:8080/healthz
# {"status":"healthy"}
```

A `503` response includes the failing component:

```json
{"status":"unhealthy","error":"postgres"}
```

### Local development (no Docker)

Start Postgres, Qdrant, and Redis separately, then:

```bash
source .env
go run ./cmd/server
```

---

## Cursor Configuration

Add to `.cursor/mcp.json` in your project (or your global Cursor MCP settings):

**Streamable HTTP (recommended):**

```json
{
  "mcpServers": {
    "shared-context": {
      "url": "http://localhost:8080/mcp",
      "headers": {
        "Authorization": "Bearer your-secret-api-key"
      }
    }
  }
}
```

**Legacy SSE:**

```json
{
  "mcpServers": {
    "shared-context": {
      "url": "http://localhost:8080/sse",
      "headers": {
        "Authorization": "Bearer your-secret-api-key"
      }
    }
  }
}
```

For remote deployments, replace `localhost:8080` with your server's host.

---

## Security

- **Bearer token auth** on all endpoints except `/healthz` and `/.well-known/*`
- **Constant-time comparison** (`crypto/subtle`) prevents timing attacks on API keys
- **Multiple API keys** supported via `API_KEYS` (comma-separated)
- **Non-root container** — the Docker image runs as a dedicated `app` user
- **No hardcoded secrets** — all configuration is environment-driven

---

## Testing

```bash
go test ./... -v
```

Test coverage spans models, ranking, embedding, tool handlers, and auth middleware.

---

## Project Structure

```
shared-context/
├── cmd/server/
│   └── main.go                    # Entry point, wiring, graceful shutdown
├── internal/
│   ├── config/
│   │   └── config.go              # Env-based configuration with validation
│   ├── model/
│   │   ├── context.go             # WorkContext, request types, validation
│   │   └── context_test.go
│   ├── store/
│   │   ├── postgres.go            # CRUD + recency/tag queries
│   │   ├── qdrant.go              # Vector upsert/search via REST API
│   │   └── redis.go               # Optional recent-changes cache
│   ├── embedding/
│   │   ├── embedding.go           # OpenAI embeddings client
│   │   └── embedding_test.go
│   ├── ranking/
│   │   ├── ranking.go             # Similarity + recency scoring
│   │   └── ranking_test.go
│   ├── mcp/
│   │   ├── protocol.go            # JSON-RPC 2.0, SSE & Streamable HTTP
│   │   ├── server.go              # Tool handler implementations
│   │   └── server_test.go
│   └── middleware/
│       ├── auth.go                # Bearer token auth middleware
│       └── auth_test.go
├── migrations/
│   └── 001_create_work_context.sql
├── docker-compose.yml
├── Dockerfile                     # Multi-stage (golang:1.25 → alpine:3.19)
├── .env.example
├── go.mod
├── go.sum
└── README.md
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
```

**Indexes:**

| Index                          | Type  | Purpose                             |
|--------------------------------|-------|-------------------------------------|
| `idx_work_context_created_at`  | B-tree (DESC) | Recency queries              |
| `idx_work_context_tags`        | GIN   | Tag-based JSONB containment filters |
| `idx_work_context_author`      | B-tree | Author lookups                     |

---

## Environment Variables

### Server

| Variable                  | Default    | Description              |
|---------------------------|------------|--------------------------|
| `SERVER_PORT`             | `8080`     | HTTP listen port         |
| `SERVER_READ_TIMEOUT`     | `30s`      | HTTP read timeout        |
| `SERVER_WRITE_TIMEOUT`    | `30s`      | HTTP write timeout       |
| `SERVER_SHUTDOWN_TIMEOUT` | `10s`      | Graceful shutdown timeout |

### PostgreSQL

| Variable            | Default          | Description       |
|---------------------|------------------|-------------------|
| `POSTGRES_HOST`     | `localhost`      | Hostname          |
| `POSTGRES_PORT`     | `5432`           | Port              |
| `POSTGRES_USER`     | `mcp`            | Username          |
| `POSTGRES_PASSWORD` | `mcp_secret`     | Password          |
| `POSTGRES_DB`       | `shared_context` | Database name     |
| `POSTGRES_SSLMODE`  | `disable`        | SSL mode          |

### Qdrant

| Variable             | Default        | Description             |
|----------------------|----------------|-------------------------|
| `QDRANT_HOST`        | `localhost`    | Hostname                |
| `QDRANT_GRPC_PORT`   | `6334`         | Port (REST API access)  |
| `QDRANT_COLLECTION`  | `work_context` | Collection name         |

### Redis (optional)

| Variable         | Default          | Description            |
|------------------|------------------|------------------------|
| `REDIS_ADDR`     | `localhost:6379` | Address (`host:port`)  |
| `REDIS_PASSWORD` | *(empty)*        | Password               |
| `REDIS_DB`       | `0`              | Database number        |
| `REDIS_TTL`      | `5m`             | Cache TTL              |

### Embeddings

| Variable              | Default                  | Description              |
|-----------------------|--------------------------|--------------------------|
| `EMBEDDING_PROVIDER`  | `openai`                 | Provider name            |
| `OPENAI_API_KEY`      | **required**             | OpenAI API key           |
| `EMBEDDING_MODEL`     | `text-embedding-3-small` | Model name               |
| `EMBEDDING_DIMENSION` | `1536`                   | Vector dimension         |

### Auth

| Variable   | Default      | Description                        |
|------------|--------------|------------------------------------|
| `API_KEYS` | **required** | Comma-separated valid API keys     |
