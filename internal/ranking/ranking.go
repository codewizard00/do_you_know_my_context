package ranking

import (
	"math"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/shared-context/mcp-server/internal/model"
	"github.com/shared-context/mcp-server/internal/store"
)

const (
	// SimilarityWeight controls how much vector similarity affects ranking.
	SimilarityWeight = 0.7

	// RecencyWeight controls how much recency affects ranking.
	RecencyWeight = 0.3

	// RecencyDecayDays is the half-life in days for the recency decay function.
	RecencyDecayDays = 7.0
)

// Rank combines vector similarity scores with recency to produce a final
// ranked list of work contexts.
//
// Formula:
//
//	final_score = (SimilarityWeight * cosine_similarity) + (RecencyWeight * recency_score)
//
// where recency_score = exp(-age_in_days * ln(2) / RecencyDecayDays)
//
// This gives a half-life decay: a context from RecencyDecayDays ago gets 0.5 recency,
// from 2*RecencyDecayDays ago gets 0.25, etc.
func Rank(vectorResults []store.VectorSearchResult, contexts []model.WorkContext) []model.ScoredContext {
	contextMap := make(map[uuid.UUID]*model.WorkContext, len(contexts))
	for i := range contexts {
		contextMap[contexts[i].ID] = &contexts[i]
	}

	now := time.Now().UTC()
	scored := make([]model.ScoredContext, 0, len(vectorResults))

	for _, vr := range vectorResults {
		wc, ok := contextMap[vr.ID]
		if !ok {
			continue
		}

		recencyScore := computeRecency(wc.CreatedAt, now)
		finalScore := (SimilarityWeight * vr.Score) + (RecencyWeight * recencyScore)

		scored = append(scored, model.ScoredContext{
			WorkContext: *wc,
			Score:       finalScore,
		})
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].Score > scored[j].Score
	})

	return scored
}

// computeRecency returns a score between 0 and 1 based on age.
// Uses exponential decay with a configurable half-life.
func computeRecency(createdAt, now time.Time) float64 {
	ageHours := now.Sub(createdAt).Hours()
	if ageHours < 0 {
		ageHours = 0
	}
	ageDays := ageHours / 24.0
	return math.Exp(-ageDays * math.Ln2 / RecencyDecayDays)
}
