package model

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// WorkContext represents a stored engineering context entry.
type WorkContext struct {
	ID        uuid.UUID `json:"id" db:"id"`
	Author    string    `json:"author" db:"author"`
	Summary   string    `json:"summary" db:"summary"`
	Details   string    `json:"details" db:"details"`
	Tags      []string  `json:"tags" db:"tags"`
	Files     []string  `json:"files" db:"files"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// TagsJSON returns tags as a JSON byte slice for Postgres storage.
func (w *WorkContext) TagsJSON() ([]byte, error) {
	return json.Marshal(w.Tags)
}

// FilesJSON returns files as a JSON byte slice for Postgres storage.
func (w *WorkContext) FilesJSON() ([]byte, error) {
	return json.Marshal(w.Files)
}

// StoreRequest is the input for the store_work_context tool.
type StoreRequest struct {
	Author    string   `json:"author"`
	Summary   string   `json:"summary"`
	Details   string   `json:"details"`
	Tags      []string `json:"tags"`
	Files     []string `json:"files"`
	Timestamp string   `json:"timestamp,omitempty"`
}

func (r *StoreRequest) Validate() error {
	if r.Author == "" {
		return fmt.Errorf("author is required")
	}
	if r.Summary == "" {
		return fmt.Errorf("summary is required")
	}
	if r.Details == "" {
		return fmt.Errorf("details is required")
	}
	if len(r.Tags) == 0 {
		return fmt.Errorf("at least one tag is required")
	}
	return nil
}

// ToWorkContext converts a StoreRequest into a WorkContext with a new UUID.
func (r *StoreRequest) ToWorkContext() (*WorkContext, error) {
	wc := &WorkContext{
		ID:      uuid.New(),
		Author:  r.Author,
		Summary: r.Summary,
		Details: r.Details,
		Tags:    r.Tags,
		Files:   r.Files,
	}

	if r.Timestamp != "" {
		t, err := time.Parse(time.RFC3339, r.Timestamp)
		if err != nil {
			return nil, fmt.Errorf("invalid timestamp format (expected RFC3339): %w", err)
		}
		wc.CreatedAt = t
	} else {
		wc.CreatedAt = time.Now().UTC()
	}

	return wc, nil
}

// RetrieveRequest is the input for the retrieve_work_context tool.
type RetrieveRequest struct {
	Query string   `json:"query"`
	Tags  []string `json:"tags,omitempty"`
	Limit int      `json:"limit,omitempty"`
}

func (r *RetrieveRequest) Validate() error {
	if r.Query == "" {
		return fmt.Errorf("query is required")
	}
	return nil
}

func (r *RetrieveRequest) EffectiveLimit() int {
	if r.Limit <= 0 || r.Limit > 50 {
		return 10
	}
	return r.Limit
}

// RecentChangesRequest is the input for the recent_changes tool.
type RecentChangesRequest struct {
	TimeRange string `json:"time_range"`
}

func (r *RecentChangesRequest) Validate() error {
	if r.TimeRange == "" {
		return fmt.Errorf("time_range is required")
	}
	return nil
}

// ParseTimeRange converts a time_range string to a duration relative to now.
func (r *RecentChangesRequest) Since() (time.Time, error) {
	now := time.Now().UTC()
	switch r.TimeRange {
	case "last_hour":
		return now.Add(-1 * time.Hour), nil
	case "last_24_hours":
		return now.Add(-24 * time.Hour), nil
	case "last_7_days":
		return now.Add(-7 * 24 * time.Hour), nil
	case "last_30_days":
		return now.Add(-30 * 24 * time.Hour), nil
	default:
		return time.Time{}, fmt.Errorf("unsupported time_range: %s (use last_hour, last_24_hours, last_7_days, last_30_days)", r.TimeRange)
	}
}

// ScoredContext holds a WorkContext with its relevance score.
type ScoredContext struct {
	WorkContext
	Score float64 `json:"score"`
}
