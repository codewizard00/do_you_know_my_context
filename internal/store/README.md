# internal/store

Storage layer — three backends, one per file.

## PostgresStore (`postgres.go`)

Relational storage for `WorkContext` records.

| Method | Description |
|--------|-------------|
| `NewPostgresStore(dsn)` | Opens connection pool; creates table if needed |
| `Insert(ctx, wc)` | Inserts a `WorkContext` row |
| `GetByIDs(ctx, ids)` | Batch-fetches records by UUID list |
| `GetRecent(ctx, since, limit)` | Ordered by `created_at DESC` since a timestamp |
| `Ping(ctx)` | Liveness check used by `/healthz` |
| `Close()` | Closes the connection pool |

Schema: `migrations/001_create_work_context.sql`

Tags and files are stored as JSONB. GIN index on `tags` enables efficient containment queries (`@>`).

## QdrantStore (`qdrant.go`)

Vector storage and approximate nearest-neighbour search.

| Method | Description |
|--------|-------------|
| `NewQdrantStore(host, port, collection, dimension)` | Creates client |
| `EnsureCollection(ctx)` | Creates collection if absent (cosine distance, 1536 dims) |
| `Upsert(ctx, id, vector, payload)` | Stores or updates a vector with metadata |
| `Search(ctx, vector, tags, limit)` | Cosine search; `tags` adds a JSONB filter |
| `Ping(ctx)` | Health check via collections list endpoint |

Communicates with Qdrant via its REST API on port 6334.

## RedisCache (`redis.go`)

Optional LRU cache for `recent_changes` results.

| Method | Description |
|--------|-------------|
| `NewRedisCache(addr, password, db, ttl)` | Connects; returns error if unavailable |
| `GetRecentChanges(ctx, timeRange)` | Returns cached slice or `nil` on miss |
| `SetRecentChanges(ctx, timeRange, contexts)` | Stores serialised results with TTL |
| `InvalidateRecentChanges(ctx)` | Deletes all recent-change cache keys |
| `Close()` | Closes the Redis client |

The cache key is `recent_changes:<time_range>`. All keys are invalidated on every `store_work_context` call to prevent stale results.

If `NewRedisCache` returns an error, the caller sets `cache = nil` and the server runs without caching.
