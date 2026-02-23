package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

// TestHandleStoreWorkContext_Validation tests input validation for the store tool.
func TestHandleStoreWorkContext_Validation(t *testing.T) {
	tests := []struct {
		name    string
		params  string
		wantErr bool
	}{
		{
			name:    "invalid json",
			params:  `{bad json`,
			wantErr: true,
		},
		{
			name:    "missing author",
			params:  `{"summary":"test","details":"test","tags":["a"]}`,
			wantErr: true,
		},
		{
			name:    "missing summary",
			params:  `{"author":"alice","details":"test","tags":["a"]}`,
			wantErr: true,
		},
		{
			name:    "missing details",
			params:  `{"author":"alice","summary":"test","tags":["a"]}`,
			wantErr: true,
		},
		{
			name:    "missing tags",
			params:  `{"author":"alice","summary":"test","details":"test"}`,
			wantErr: true,
		},
	}

	// Create a server with nil dependencies - we're only testing validation
	// which runs before any storage calls.
	s := &Server{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.HandleStoreWorkContext(context.Background(), json.RawMessage(tt.params))
			if (err != nil) != tt.wantErr {
				t.Errorf("HandleStoreWorkContext() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestHandleRetrieveWorkContext_Validation tests input validation for the retrieve tool.
func TestHandleRetrieveWorkContext_Validation(t *testing.T) {
	tests := []struct {
		name    string
		params  string
		wantErr bool
	}{
		{
			name:    "invalid json",
			params:  `{bad json`,
			wantErr: true,
		},
		{
			name:    "missing query",
			params:  `{"tags":["auth"]}`,
			wantErr: true,
		},
	}

	s := &Server{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.HandleRetrieveWorkContext(context.Background(), json.RawMessage(tt.params))
			if (err != nil) != tt.wantErr {
				t.Errorf("HandleRetrieveWorkContext() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestHandleRecentChanges_Validation tests input validation for the recent_changes tool.
func TestHandleRecentChanges_Validation(t *testing.T) {
	tests := []struct {
		name    string
		params  string
		wantErr bool
	}{
		{
			name:    "invalid json",
			params:  `{bad json`,
			wantErr: true,
		},
		{
			name:    "missing time_range",
			params:  `{}`,
			wantErr: true,
		},
	}

	s := &Server{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.HandleRecentChanges(context.Background(), json.RawMessage(tt.params))
			if (err != nil) != tt.wantErr {
				t.Errorf("HandleRecentChanges() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestToolsList verifies the tool definitions are well-formed.
func TestToolsList(t *testing.T) {
	transport := &Transport{}
	result := transport.handleToolsList()

	if len(result.Tools) != 3 {
		t.Fatalf("expected 3 tools, got %d", len(result.Tools))
	}

	expectedNames := map[string]bool{
		"store_work_context":    false,
		"retrieve_work_context": false,
		"recent_changes":        false,
	}

	for _, tool := range result.Tools {
		if _, ok := expectedNames[tool.Name]; !ok {
			t.Errorf("unexpected tool: %s", tool.Name)
		}
		expectedNames[tool.Name] = true

		if tool.Description == "" {
			t.Errorf("tool %s has empty description", tool.Name)
		}

		// Verify InputSchema is valid JSON
		var schema map[string]interface{}
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			t.Errorf("tool %s has invalid input schema: %v", tool.Name, err)
		}

		// Verify it has "type": "object"
		if schema["type"] != "object" {
			t.Errorf("tool %s schema type = %v, want object", tool.Name, schema["type"])
		}

		// Verify it has required fields
		if _, ok := schema["required"]; !ok {
			t.Errorf("tool %s schema missing 'required' field", tool.Name)
		}
	}

	for name, found := range expectedNames {
		if !found {
			t.Errorf("missing expected tool: %s", name)
		}
	}
}

// TestInitialize verifies the initialize response.
func TestInitialize(t *testing.T) {
	transport := &Transport{}
	result := transport.handleInitialize()

	if result.ProtocolVersion != "2024-11-05" {
		t.Errorf("protocol version = %s, want 2024-11-05", result.ProtocolVersion)
	}
	if result.ServerInfo.Name != "shared-context-mcp" {
		t.Errorf("server name = %s, want shared-context-mcp", result.ServerInfo.Name)
	}
	if result.Capabilities.Tools == nil {
		t.Error("expected tools capability to be non-nil")
	}
}
