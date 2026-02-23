# internal/mcp

MCP protocol transport and tool handler implementations.

## Files

### `protocol.go` — Transport Layer

Implements the JSON-RPC 2.0 message framing and two HTTP transports:

| Transport | Path | Notes |
|-----------|------|-------|
| Streamable HTTP | `POST /mcp` | Recommended; bidirectional |
| Legacy SSE | `GET /sse` + `POST /message` | For older MCP clients |

**MCP Lifecycle handled:**
- `initialize` — returns server capabilities and tool list
- `tools/list` — returns all three tool definitions with their JSON schemas
- `tools/call` — dispatches to the correct `Server` handler

### `server.go` — Tool Handlers

| Handler | Tool | Stores to |
|---------|------|-----------|
| `HandleStoreWorkContext` | `store_work_context` | Postgres + Qdrant; invalidates Redis |
| `HandleRetrieveWorkContext` | `retrieve_work_context` | reads Qdrant → Postgres → ranking |
| `HandleRecentChanges` | `recent_changes` | reads Redis cache → Postgres |

## Adding a New Tool

1. Define request/response types in `internal/model/context.go`
2. Add the handler method to `Server` in `server.go`
3. Add the tool definition (name, description, JSON schema) to the tool list in `protocol.go`
4. Add the dispatch case in the `tools/call` switch in `protocol.go`
5. Add tests in `server_test.go`

## Error Handling

Handlers return `(interface{}, error)`. The transport layer converts errors into JSON-RPC error responses with code `-32603` (Internal Error). Validation errors use `-32602` (Invalid Params).
