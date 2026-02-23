package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/shared-context/mcp-server/internal/config"
	"github.com/shared-context/mcp-server/internal/embedding"
	"github.com/shared-context/mcp-server/internal/mcp"
	"github.com/shared-context/mcp-server/internal/middleware"
	"github.com/shared-context/mcp-server/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("fatal error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	logger.Info("starting shared-context MCP server",
		"port", cfg.Server.Port,
		"postgres_host", cfg.Postgres.Host,
		"qdrant_host", cfg.Qdrant.Host,
	)

	// Initialize Postgres
	pg, err := store.NewPostgresStore(cfg.Postgres.DSN())
	if err != nil {
		return fmt.Errorf("connecting to postgres: %w", err)
	}
	defer pg.Close()
	logger.Info("connected to postgres")

	// Initialize Qdrant
	qdrant, err := store.NewQdrantStore(cfg.Qdrant.Host, cfg.Qdrant.Port, cfg.Qdrant.Collection, cfg.Embedding.Dimension)
	if err != nil {
		return fmt.Errorf("connecting to qdrant: %w", err)
	}

	ctx := context.Background()
	if err := qdrant.EnsureCollection(ctx); err != nil {
		return fmt.Errorf("ensuring qdrant collection: %w", err)
	}
	logger.Info("connected to qdrant", "collection", cfg.Qdrant.Collection)

	// Initialize Redis (optional, non-fatal)
	var cache *store.RedisCache
	cache, err = store.NewRedisCache(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB, cfg.Redis.TTL)
	if err != nil {
		logger.Warn("redis not available, running without cache", "error", err)
		cache = nil
	} else {
		defer cache.Close()
		logger.Info("connected to redis")
	}

	// Initialize embedding client
	embedder := embedding.NewClient(cfg.Embedding.APIKey, cfg.Embedding.Model)

	// Create MCP server and transport
	mcpServer := mcp.NewServer(pg, qdrant, cache, embedder, logger)
	transport := mcp.NewTransport(mcpServer, logger)

	// Build HTTP mux
	mux := http.NewServeMux()
	mux.HandleFunc("/sse", transport.HandleSSE)
	mux.HandleFunc("/message", transport.HandleMessage)
	mux.HandleFunc("/mcp", transport.HandleStreamable)
	mux.HandleFunc("/healthz", handleHealth(pg, qdrant))

	// Apply auth middleware
	authedHandler := middleware.APIKeyAuth(cfg.Auth.APIKeys, logger)(mux)

	// Create HTTP server
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      authedHandler,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Graceful shutdown
	errCh := make(chan error, 1)
	go func() {
		logger.Info("HTTP server listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("server error: %w", err)
		}
		close(errCh)
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-quit:
		logger.Info("received shutdown signal", "signal", sig)
	case err := <-errCh:
		return err
	}

	// Shutdown with timeout
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("server shutdown: %w", err)
	}

	logger.Info("server stopped gracefully")
	return nil
}

func handleHealth(pg *store.PostgresStore, qdrant *store.QdrantStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		if err := pg.Ping(ctx); err != nil {
			http.Error(w, `{"status":"unhealthy","error":"postgres"}`, http.StatusServiceUnavailable)
			return
		}
		if err := qdrant.Ping(ctx); err != nil {
			http.Error(w, `{"status":"unhealthy","error":"qdrant"}`, http.StatusServiceUnavailable)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"healthy"}`))
	}
}
