# Setup Guide

## Prerequisites

| Tool | Version | Notes |
|------|---------|-------|
| Docker & Docker Compose | any recent | For containerised deployment |
| Go | 1.25+ | Only needed for local dev outside Docker |
| OpenAI API key | — | Required for embedding generation |

---

## Quick Start (Docker)

```bash
# 1. Copy and edit environment file
cp .env.example .env
# → Set OPENAI_API_KEY and API_KEYS

# 2. Start all services
docker compose up -d

# 3. Verify
curl http://localhost:8080/healthz
# {"status":"healthy"}
```

---

## Environment Variables

### Server

| Variable | Default | Description |
|----------|---------|-------------|
| `SERVER_PORT` | `8080` | HTTP listen port |
| `SERVER_READ_TIMEOUT` | `30s` | HTTP read timeout |
| `SERVER_WRITE_TIMEOUT` | `30s` | HTTP write timeout |
| `SERVER_SHUTDOWN_TIMEOUT` | `10s` | Graceful shutdown window |

### PostgreSQL

| Variable | Default | Description |
|----------|---------|-------------|
| `POSTGRES_HOST` | `localhost` | Hostname |
| `POSTGRES_PORT` | `5432` | Port |
| `POSTGRES_USER` | `mcp` | Username |
| `POSTGRES_PASSWORD` | `mcp_secret` | Password |
| `POSTGRES_DB` | `shared_context` | Database name |
| `POSTGRES_SSLMODE` | `disable` | SSL mode |

### Qdrant

| Variable | Default | Description |
|----------|---------|-------------|
| `QDRANT_HOST` | `localhost` | Hostname |
| `QDRANT_GRPC_PORT` | `6334` | REST API port |
| `QDRANT_COLLECTION` | `work_context` | Collection name |

### Redis (optional)

| Variable | Default | Description |
|----------|---------|-------------|
| `REDIS_ADDR` | `localhost:6379` | `host:port` |
| `REDIS_PASSWORD` | *(empty)* | Password |
| `REDIS_DB` | `0` | Database number |
| `REDIS_TTL` | `5m` | Cache TTL for recent-changes |

> Redis is optional. The server starts successfully without it; recent-changes queries just won't be cached.

### Embedding

| Variable | Default | Description |
|----------|---------|-------------|
| `EMBEDDING_PROVIDER` | `openai` | Provider (only `openai` supported) |
| `OPENAI_API_KEY` | **required** | OpenAI API key |
| `EMBEDDING_MODEL` | `text-embedding-3-small` | Model name |
| `EMBEDDING_DIMENSION` | `1536` | Vector dimension (must match model) |

### Auth

| Variable | Default | Description |
|----------|---------|-------------|
| `API_KEYS` | **required** | Comma-separated valid Bearer tokens |

---

## Docker Services

`docker compose up -d` starts four containers:

| Service | Host Port | Image |
|---------|-----------|-------|
| `mcp-server` | `8080` | Built from `Dockerfile` |
| `postgres` | `5432` | `postgres:16-alpine` |
| `qdrant` | `6333` (HTTP), `6334` (gRPC) | `qdrant/qdrant:v1.9.7` |
| `redis` | `6380` | `redis:7-alpine` |

Postgres migrations in `migrations/` run automatically on first start via `docker-entrypoint-initdb.d`. The MCP server uses `depends_on` with health checks to wait for all dependencies.

---

## Local Development (no Docker)

Start Postgres, Qdrant, and Redis separately (or use Docker for just those), then:

```bash
source .env
go run ./cmd/server
```

---

## Cursor / IDE Integration

Add to `.cursor/mcp.json` (project-level) or your global Cursor MCP settings:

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

Restart Cursor after editing `mcp.json`.

---

## Health Check

```bash
# Healthy
curl http://localhost:8080/healthz
# {"status":"healthy"}

# Unhealthy (example)
# {"status":"unhealthy","error":"postgres"}
```

The health endpoint checks Postgres and Qdrant connectivity. Redis failures are non-fatal and do not affect the health response.

---

## Running Tests

```bash
go test ./... -v
go test ./... -race       # with race detector
go test ./internal/ranking/... -v  # single package
```

Integration tests require running Postgres and Qdrant. Use `docker compose up -d` first.
