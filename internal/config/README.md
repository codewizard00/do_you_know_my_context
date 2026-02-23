# internal/config

Environment-based configuration with validation.

## Usage

```go
cfg, err := config.Load()
// cfg.Postgres.DSN(), cfg.Server.Port, cfg.Auth.APIKeys, …
```

`Load()` reads all values from environment variables, applies defaults, then calls `validate()` which returns an error if any required field is missing.

## Required Variables

| Variable | Notes |
|----------|-------|
| `OPENAI_API_KEY` | No default — startup fails without it |
| `API_KEYS` | Comma-separated; no default — startup fails without it |

## Config Structs

| Struct | Fields |
|--------|--------|
| `ServerConfig` | Port, ReadTimeout, WriteTimeout, ShutdownTimeout |
| `PostgresConfig` | Host, Port, User, Password, DBName, SSLMode; `DSN()` method |
| `QdrantConfig` | Host, Port, Collection; `Addr()` method |
| `RedisConfig` | Addr, Password, DB, TTL |
| `EmbeddingConfig` | Provider, APIKey, Model, Dimension |
| `AuthConfig` | APIKeys `[]string` |

See `docs/setup.md` for a full variable reference with defaults.
