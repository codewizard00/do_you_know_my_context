package ranking

import (
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/shared-context/mcp-server/internal/model"
	"github.com/shared-context/mcp-server/internal/store"
)

func TestComputeRecency(t *testing.T) {
	now := time.Now().UTC()

	tests := []struct {
		name      string
		createdAt time.Time
		wantMin   float64
		wantMax   float64
	}{
		{
			name:      "just now",
			createdAt: now,
			wantMin:   0.99,
			wantMax:   1.01,
		},
		{
			name:      "half-life ago (7 days)",
			createdAt: now.Add(-7 * 24 * time.Hour),
			wantMin:   0.49,
			wantMax:   0.51,
		},
		{
			name:      "two half-lives ago (14 days)",
			createdAt: now.Add(-14 * 24 * time.Hour),
			wantMin:   0.24,
			wantMax:   0.26,
		},
		{
			name:      "future timestamp",
			createdAt: now.Add(1 * time.Hour),
			wantMin:   0.99,
			wantMax:   1.01,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := computeRecency(tt.createdAt, now)
			if got < tt.wantMin || got > tt.wantMax {
				t.Errorf("computeRecency() = %f, want between %f and %f", got, tt.wantMin, tt.wantMax)
			}
		})
	}
}

func TestRank(t *testing.T) {
	now := time.Now().UTC()
	id1 := uuid.New()
	id2 := uuid.New()
	id3 := uuid.New()

	vectorResults := []store.VectorSearchResult{
		{ID: id1, Score: 0.95}, // high similarity, old
		{ID: id2, Score: 0.80}, // medium similarity, recent
		{ID: id3, Score: 0.70}, // low similarity, very recent
	}

	contexts := []model.WorkContext{
		{ID: id1, Author: "alice", Summary: "Old high-sim", CreatedAt: now.Add(-30 * 24 * time.Hour)},
		{ID: id2, Author: "bob", Summary: "Recent med-sim", CreatedAt: now.Add(-1 * time.Hour)},
		{ID: id3, Author: "carol", Summary: "Very recent low-sim", CreatedAt: now.Add(-5 * time.Minute)},
	}

	scored := Rank(vectorResults, contexts)

	if len(scored) != 3 {
		t.Fatalf("expected 3 results, got %d", len(scored))
	}

	// Results should be sorted by final score descending
	for i := 1; i < len(scored); i++ {
		if scored[i].Score > scored[i-1].Score {
			t.Errorf("results not sorted: score[%d]=%f > score[%d]=%f",
				i, scored[i].Score, i-1, scored[i-1].Score)
		}
	}

	// The very recent item (id3) with low similarity should beat the
	// old item (id1) with high similarity because recency boosts it.
	// id1: 0.7*0.95 + 0.3*~0.05 = 0.665 + 0.015 = ~0.68
	// id3: 0.7*0.70 + 0.3*~1.0  = 0.49  + 0.30  = ~0.79
	// So id3 should rank above id1.
	id1Rank := -1
	id3Rank := -1
	for i, s := range scored {
		if s.ID == id1 {
			id1Rank = i
		}
		if s.ID == id3 {
			id3Rank = i
		}
	}
	if id3Rank > id1Rank {
		t.Errorf("expected very recent low-sim (id3 rank=%d) to beat old high-sim (id1 rank=%d)", id3Rank, id1Rank)
	}

	// All scores should be between 0 and 1
	for _, s := range scored {
		if s.Score < 0 || s.Score > 1+1e-9 {
			t.Errorf("score %f out of expected range [0, 1]", s.Score)
		}
	}
}

func TestRank_MissingContext(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()

	vectorResults := []store.VectorSearchResult{
		{ID: id1, Score: 0.9},
		{ID: id2, Score: 0.8}, // no matching context
	}

	contexts := []model.WorkContext{
		{ID: id1, Author: "alice", Summary: "Present", CreatedAt: time.Now().UTC()},
	}

	scored := Rank(vectorResults, contexts)

	if len(scored) != 1 {
		t.Errorf("expected 1 result (skipping missing context), got %d", len(scored))
	}
	if scored[0].ID != id1 {
		t.Errorf("expected id1, got %s", scored[0].ID)
	}
}

func TestRank_EmptyInput(t *testing.T) {
	scored := Rank(nil, nil)
	if len(scored) != 0 {
		t.Errorf("expected 0 results, got %d", len(scored))
	}
}

func TestRecencyDecayIsExponential(t *testing.T) {
	now := time.Now().UTC()

	// Check the exponential property: recency(2*halflife) = recency(halflife)^2
	halflife := computeRecency(now.Add(-time.Duration(RecencyDecayDays*24)*time.Hour), now)
	doubleHL := computeRecency(now.Add(-time.Duration(2*RecencyDecayDays*24)*time.Hour), now)

	expected := halflife * halflife
	if math.Abs(doubleHL-expected) > 0.01 {
		t.Errorf("exponential decay property violated: 2*halflife=%f, halflife^2=%f", doubleHL, expected)
	}
}
