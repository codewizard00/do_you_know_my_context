package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// QdrantStore handles vector storage and similarity search via Qdrant REST API.
type QdrantStore struct {
	baseURL    string
	collection string
	dimension  int
	client     *http.Client
}

func NewQdrantStore(host string, port int, collection string, dimension int) (*QdrantStore, error) {
	qs := &QdrantStore{
		baseURL:    fmt.Sprintf("http://%s:%d", host, port),
		collection: collection,
		dimension:  dimension,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
	return qs, nil
}

// EnsureCollection creates the collection if it doesn't exist.
func (s *QdrantStore) EnsureCollection(ctx context.Context) error {
	// Check if collection exists
	url := fmt.Sprintf("%s/collections/%s", s.baseURL, s.collection)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("checking collection: %w", err)
	}
	resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return nil // already exists
	}

	// Create collection
	body := map[string]interface{}{
		"vectors": map[string]interface{}{
			"size":     s.dimension,
			"distance": "Cosine",
		},
	}
	return s.put(ctx, url, body)
}

// Upsert stores a vector with its associated metadata.
func (s *QdrantStore) Upsert(ctx context.Context, id uuid.UUID, vector []float32, payload map[string]interface{}) error {
	url := fmt.Sprintf("%s/collections/%s/points", s.baseURL, s.collection)

	body := map[string]interface{}{
		"points": []map[string]interface{}{
			{
				"id":      id.String(),
				"vector":  vector,
				"payload": payload,
			},
		},
	}

	return s.put(ctx, url, body)
}

// VectorSearchResult holds an ID and its similarity score from Qdrant.
type VectorSearchResult struct {
	ID    uuid.UUID
	Score float64
}

// Search performs a vector similarity search, optionally filtered by tags.
func (s *QdrantStore) Search(ctx context.Context, vector []float32, tags []string, limit int) ([]VectorSearchResult, error) {
	url := fmt.Sprintf("%s/collections/%s/points/search", s.baseURL, s.collection)

	body := map[string]interface{}{
		"vector":       vector,
		"limit":        limit,
		"with_payload": false,
	}

	if len(tags) > 0 {
		body["filter"] = map[string]interface{}{
			"should": buildTagFilters(tags),
		}
	}

	respBody, err := s.post(ctx, url, body)
	if err != nil {
		return nil, fmt.Errorf("qdrant search: %w", err)
	}

	var searchResp struct {
		Result []struct {
			ID    string  `json:"id"`
			Score float64 `json:"score"`
		} `json:"result"`
	}
	if err := json.Unmarshal(respBody, &searchResp); err != nil {
		return nil, fmt.Errorf("unmarshaling search response: %w", err)
	}

	results := make([]VectorSearchResult, 0, len(searchResp.Result))
	for _, r := range searchResp.Result {
		id, err := uuid.Parse(r.ID)
		if err != nil {
			continue
		}
		results = append(results, VectorSearchResult{
			ID:    id,
			Score: r.Score,
		})
	}
	return results, nil
}

// Ping checks connectivity to Qdrant.
func (s *QdrantStore) Ping(ctx context.Context) error {
	url := fmt.Sprintf("%s/healthz", s.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("qdrant health check returned %d", resp.StatusCode)
	}
	return nil
}

func buildTagFilters(tags []string) []map[string]interface{} {
	filters := make([]map[string]interface{}, len(tags))
	for i, tag := range tags {
		filters[i] = map[string]interface{}{
			"key": "tags",
			"match": map[string]interface{}{
				"value": tag,
			},
		}
	}
	return filters
}

func (s *QdrantStore) put(ctx context.Context, url string, body interface{}) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshaling request body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("creating PUT request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("executing PUT request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("qdrant PUT %s returned %d: %s", url, resp.StatusCode, string(respBody))
	}
	return nil
}

func (s *QdrantStore) post(ctx context.Context, url string, body interface{}) ([]byte, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshaling request body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("creating POST request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing POST request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("qdrant POST %s returned %d: %s", url, resp.StatusCode, string(respBody))
	}
	return respBody, nil
}
