# internal/embedding

OpenAI embeddings client.

## Usage

```go
client := embedding.NewClient(apiKey, model)
vector, err := client.Generate(ctx, "text to embed")
// vector is []float64 with len == EMBEDDING_DIMENSION (default 1536)
```

## Key Functions

| Function | Description |
|----------|-------------|
| `NewClient(apiKey, model)` | Creates the HTTP-based OpenAI client |
| `(*Client).Generate(ctx, text)` | Calls OpenAI Embeddings API; returns `[]float64` |
| `BuildSearchText(summary, details, tags)` | Concatenates fields into a single string for richer embeddings |

## `BuildSearchText`

Rather than embedding just the summary, we combine:
```
<summary>
<details>
tags: <tag1>, <tag2>, ...
```

This produces better semantic search results because the query is also just a plain string, so the embedding space is more consistent.

## Model

Default: `text-embedding-3-small` (1536 dimensions).
Override via `EMBEDDING_MODEL` env var. If you change the model, update `EMBEDDING_DIMENSION` to match and re-create the Qdrant collection.
