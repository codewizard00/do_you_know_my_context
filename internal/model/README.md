# internal/model

Domain types for the shared-context service.

## Types

### `WorkContext`
The core entity — one unit of stored engineering knowledge.

| Field | Type | Notes |
|-------|------|-------|
| `ID` | `uuid.UUID` | Generated on creation |
| `Author` | `string` | Who stored this |
| `Summary` | `string` | One-line description |
| `Details` | `string` | Full text — snippets, steps, context |
| `Tags` | `[]string` | Categorisation tags |
| `Files` | `[]string` | Related file paths |
| `CreatedAt` | `time.Time` | UTC timestamp |

### Request Types

| Type | Tool | Key Validation |
|------|------|----------------|
| `StoreRequest` | `store_work_context` | author, summary, details, tags all required |
| `RetrieveRequest` | `retrieve_work_context` | query required; limit 1–50 (default 10) |
| `RecentChangesRequest` | `recent_changes` | time_range must be one of the four allowed values |

`StoreRequest.ToWorkContext()` generates a UUID and parses an optional RFC3339 timestamp.

`RetrieveRequest.EffectiveLimit()` clamps the requested limit to the 1–50 range.

`RecentChangesRequest.Since()` converts the `time_range` string to a `time.Time`.
