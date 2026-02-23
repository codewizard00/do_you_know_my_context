package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/shared-context/mcp-server/internal/embedding"
	"github.com/shared-context/mcp-server/internal/model"
	"github.com/shared-context/mcp-server/internal/ranking"
	"github.com/shared-context/mcp-server/internal/store"
)

// Server implements the MCP tool handlers.
type Server struct {
	pg       *store.PostgresStore
	qdrant   *store.QdrantStore
	cache    *store.RedisCache // may be nil
	embedder *embedding.Client
	logger   *slog.Logger
}

func NewServer(pg *store.PostgresStore, qdrant *store.QdrantStore, cache *store.RedisCache, embedder *embedding.Client, logger *slog.Logger) *Server {
	return &Server{
		pg:       pg,
		qdrant:   qdrant,
		cache:    cache,
		embedder: embedder,
		logger:   logger,
	}
}

// HandleStoreWorkContext processes the store_work_context tool call.
func (s *Server) HandleStoreWorkContext(ctx context.Context, params json.RawMessage) (interface{}, error) {
	var req model.StoreRequest
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("validation error: %w", err)
	}

	wc, err := req.ToWorkContext()
	if err != nil {
		return nil, fmt.Errorf("creating work context: %w", err)
	}

	s.logger.Info("storing work context",
		"id", wc.ID,
		"author", wc.Author,
		"summary", wc.Summary,
		"tags", wc.Tags,
	)

	// Store in Postgres
	if err := s.pg.Insert(ctx, wc); err != nil {
		return nil, fmt.Errorf("storing in postgres: %w", err)
	}

	// Generate embedding
	searchText := embedding.BuildSearchText(wc.Summary, wc.Details, wc.Tags)
	vector, err := s.embedder.Generate(ctx, searchText)
	if err != nil {
		s.logger.Error("failed to generate embedding, context stored without vector",
			"id", wc.ID,
			"error", err,
		)
		return map[string]interface{}{
			"id":      wc.ID.String(),
			"status":  "stored_without_embedding",
			"message": "Context stored in Postgres but embedding generation failed. Semantic search may not find this entry.",
		}, nil
	}

	// Store in Qdrant
	payload := map[string]interface{}{
		"author":     wc.Author,
		"tags":       wc.Tags,
		"created_at": wc.CreatedAt.Unix(),
	}
	if err := s.qdrant.Upsert(ctx, wc.ID, vector, payload); err != nil {
		s.logger.Error("failed to store vector in qdrant",
			"id", wc.ID,
			"error", err,
		)
		return map[string]interface{}{
			"id":      wc.ID.String(),
			"status":  "stored_without_vector",
			"message": "Context stored in Postgres but vector storage failed.",
		}, nil
	}

	// Invalidate recent changes cache
	if s.cache != nil {
		if err := s.cache.InvalidateRecentChanges(ctx); err != nil {
			s.logger.Warn("failed to invalidate cache", "error", err)
		}
	}

	s.logger.Info("work context stored successfully", "id", wc.ID)
	return map[string]interface{}{
		"id":     wc.ID.String(),
		"status": "stored",
	}, nil
}

// HandleRetrieveWorkContext processes the retrieve_work_context tool call.
func (s *Server) HandleRetrieveWorkContext(ctx context.Context, params json.RawMessage) (interface{}, error) {
	var req model.RetrieveRequest
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("validation error: %w", err)
	}

	limit := req.EffectiveLimit()

	s.logger.Info("retrieving work context",
		"query", req.Query,
		"tags", req.Tags,
		"limit", limit,
	)

	// Generate query embedding
	vector, err := s.embedder.Generate(ctx, req.Query)
	if err != nil {
		return nil, fmt.Errorf("generating query embedding: %w", err)
	}

	// Search Qdrant (fetch more than limit to allow for reranking)
	fetchLimit := limit * 2
	if fetchLimit < 20 {
		fetchLimit = 20
	}
	vectorResults, err := s.qdrant.Search(ctx, vector, req.Tags, fetchLimit)
	if err != nil {
		return nil, fmt.Errorf("vector search: %w", err)
	}

	if len(vectorResults) == 0 {
		return map[string]interface{}{
			"results": []interface{}{},
			"count":   0,
		}, nil
	}

	// Fetch full context from Postgres
	ids := make([]uuid.UUID, len(vectorResults))
	for i, vr := range vectorResults {
		ids[i] = vr.ID
	}
	contexts, err := s.pg.GetByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("fetching contexts from postgres: %w", err)
	}

	// Rank by similarity + recency
	scored := ranking.Rank(vectorResults, contexts)

	// Trim to requested limit
	if len(scored) > limit {
		scored = scored[:limit]
	}

	s.logger.Info("retrieved work contexts", "count", len(scored))
	return map[string]interface{}{
		"results": scored,
		"count":   len(scored),
	}, nil
}

// HandleRecentChanges processes the recent_changes tool call.
func (s *Server) HandleRecentChanges(ctx context.Context, params json.RawMessage) (interface{}, error) {
	var req model.RecentChangesRequest
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("validation error: %w", err)
	}

	s.logger.Info("fetching recent changes", "time_range", req.TimeRange)

	// Try cache first
	if s.cache != nil {
		cached, err := s.cache.GetRecentChanges(ctx, req.TimeRange)
		if err != nil {
			s.logger.Warn("cache read error", "error", err)
		} else if cached != nil {
			s.logger.Info("returning cached recent changes", "count", len(cached))
			return map[string]interface{}{
				"results": cached,
				"count":   len(cached),
				"cached":  true,
			}, nil
		}
	}

	since, err := req.Since()
	if err != nil {
		return nil, fmt.Errorf("parsing time range: %w", err)
	}

	contexts, err := s.pg.GetRecent(ctx, since, 50)
	if err != nil {
		return nil, fmt.Errorf("fetching recent contexts: %w", err)
	}

	// Populate cache
	if s.cache != nil {
		if err := s.cache.SetRecentChanges(ctx, req.TimeRange, contexts); err != nil {
			s.logger.Warn("cache write error", "error", err)
		}
	}

	s.logger.Info("returning recent changes", "count", len(contexts))
	return map[string]interface{}{
		"results": contexts,
		"count":   len(contexts),
		"cached":  false,
	}, nil
}
