package model

import (
	"testing"
	"time"
)

func TestStoreRequest_Validate(t *testing.T) {
	tests := []struct {
		name    string
		req     StoreRequest
		wantErr bool
	}{
		{
			name: "valid request",
			req: StoreRequest{
				Author:  "alice",
				Summary: "Fixed auth bug",
				Details: "The JWT token was not being refreshed properly.",
				Tags:    []string{"auth", "bugfix"},
				Files:   []string{"auth/jwt.go"},
			},
			wantErr: false,
		},
		{
			name: "missing author",
			req: StoreRequest{
				Summary: "Fixed auth bug",
				Details: "Details here.",
				Tags:    []string{"auth"},
			},
			wantErr: true,
		},
		{
			name: "missing summary",
			req: StoreRequest{
				Author:  "alice",
				Details: "Details here.",
				Tags:    []string{"auth"},
			},
			wantErr: true,
		},
		{
			name: "missing details",
			req: StoreRequest{
				Author:  "alice",
				Summary: "Fixed auth bug",
				Tags:    []string{"auth"},
			},
			wantErr: true,
		},
		{
			name: "missing tags",
			req: StoreRequest{
				Author:  "alice",
				Summary: "Fixed auth bug",
				Details: "Details here.",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.req.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestStoreRequest_ToWorkContext(t *testing.T) {
	t.Run("with explicit timestamp", func(t *testing.T) {
		req := StoreRequest{
			Author:    "alice",
			Summary:   "Test",
			Details:   "Test details",
			Tags:      []string{"test"},
			Timestamp: "2024-01-15T10:30:00Z",
		}
		wc, err := req.ToWorkContext()
		if err != nil {
			t.Fatal(err)
		}
		if wc.CreatedAt.Year() != 2024 || wc.CreatedAt.Month() != 1 || wc.CreatedAt.Day() != 15 {
			t.Errorf("unexpected timestamp: %v", wc.CreatedAt)
		}
	})

	t.Run("without timestamp defaults to now", func(t *testing.T) {
		req := StoreRequest{
			Author:  "alice",
			Summary: "Test",
			Details: "Test details",
			Tags:    []string{"test"},
		}
		before := time.Now().UTC()
		wc, err := req.ToWorkContext()
		if err != nil {
			t.Fatal(err)
		}
		after := time.Now().UTC()
		if wc.CreatedAt.Before(before) || wc.CreatedAt.After(after) {
			t.Errorf("created_at %v not between %v and %v", wc.CreatedAt, before, after)
		}
	})

	t.Run("invalid timestamp format", func(t *testing.T) {
		req := StoreRequest{
			Author:    "alice",
			Summary:   "Test",
			Details:   "Test details",
			Tags:      []string{"test"},
			Timestamp: "not-a-timestamp",
		}
		_, err := req.ToWorkContext()
		if err == nil {
			t.Error("expected error for invalid timestamp")
		}
	})

	t.Run("generates UUID", func(t *testing.T) {
		req := StoreRequest{
			Author:  "alice",
			Summary: "Test",
			Details: "Test details",
			Tags:    []string{"test"},
		}
		wc, err := req.ToWorkContext()
		if err != nil {
			t.Fatal(err)
		}
		if wc.ID.String() == "00000000-0000-0000-0000-000000000000" {
			t.Error("expected non-zero UUID")
		}
	})
}

func TestRetrieveRequest_Validate(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		req := RetrieveRequest{Query: "how to fix auth"}
		if err := req.Validate(); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("missing query", func(t *testing.T) {
		req := RetrieveRequest{}
		if err := req.Validate(); err == nil {
			t.Error("expected error for missing query")
		}
	})
}

func TestRetrieveRequest_EffectiveLimit(t *testing.T) {
	tests := []struct {
		limit int
		want  int
	}{
		{0, 10},
		{-1, 10},
		{5, 5},
		{50, 50},
		{51, 10},
		{100, 10},
	}
	for _, tt := range tests {
		req := RetrieveRequest{Query: "test", Limit: tt.limit}
		if got := req.EffectiveLimit(); got != tt.want {
			t.Errorf("EffectiveLimit(%d) = %d, want %d", tt.limit, got, tt.want)
		}
	}
}

func TestRecentChangesRequest_Since(t *testing.T) {
	tests := []struct {
		timeRange string
		wantErr   bool
		minAge    time.Duration
		maxAge    time.Duration
	}{
		{"last_hour", false, 59 * time.Minute, 61 * time.Minute},
		{"last_24_hours", false, 23 * time.Hour, 25 * time.Hour},
		{"last_7_days", false, 6*24*time.Hour + 23*time.Hour, 7*24*time.Hour + time.Hour},
		{"last_30_days", false, 29*24*time.Hour + 23*time.Hour, 30*24*time.Hour + time.Hour},
		{"invalid", true, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.timeRange, func(t *testing.T) {
			req := RecentChangesRequest{TimeRange: tt.timeRange}
			since, err := req.Since()
			if (err != nil) != tt.wantErr {
				t.Errorf("Since() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				age := time.Since(since)
				if age < tt.minAge || age > tt.maxAge {
					t.Errorf("Since() age = %v, want between %v and %v", age, tt.minAge, tt.maxAge)
				}
			}
		})
	}
}
