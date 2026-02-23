package embedding

import (
	"testing"
)

func TestBuildSearchText(t *testing.T) {
	tests := []struct {
		name    string
		summary string
		details string
		tags    []string
		want    string
	}{
		{
			name:    "with tags",
			summary: "Fixed auth bug",
			details: "The JWT was not refreshed.",
			tags:    []string{"auth", "jwt", "bugfix"},
			want:    "Fixed auth bug\nThe JWT was not refreshed.\nTags: auth, jwt, bugfix",
		},
		{
			name:    "without tags",
			summary: "Fixed auth bug",
			details: "The JWT was not refreshed.",
			tags:    nil,
			want:    "Fixed auth bug\nThe JWT was not refreshed.",
		},
		{
			name:    "single tag",
			summary: "Summary",
			details: "Details",
			tags:    []string{"single"},
			want:    "Summary\nDetails\nTags: single",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildSearchText(tt.summary, tt.details, tt.tags)
			if got != tt.want {
				t.Errorf("BuildSearchText() =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}
