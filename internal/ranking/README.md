# internal/ranking

Scoring and ranking of retrieved work contexts.

## Algorithm

```
score = 0.7 × cosine_similarity + 0.3 × recency
recency = exp(-age_days × ln2 / 7)
```

The 7-day half-life means:

| Age | Recency Factor |
|-----|----------------|
| now | 1.00 |
| 1 day | 0.91 |
| 3 days | 0.74 |
| 7 days | 0.50 |
| 14 days | 0.25 |
| 30 days | 0.05 |

Recent context is prioritised, but a highly similar older entry can still outrank a less-similar recent one.

## API

```go
scored := ranking.Rank(vectorResults, pgContexts)
// Returns []ScoredContext sorted by score descending
```

`Rank` joins Qdrant vector results (IDs + similarity scores) with the full `WorkContext` records from Postgres, computes the weighted score for each, and returns them sorted highest-first.

## Tuning

The weights (`0.7` / `0.3`) and the half-life (`7 days`) are constants in `ranking.go`. Adjust them if your team's knowledge has different temporal characteristics.
