package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/shared-context/mcp-server/internal/model"
)

// RedisCache provides optional caching for frequently accessed contexts.
type RedisCache struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedisCache(addr, password string, db int, ttl time.Duration) (*RedisCache, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("pinging redis: %w", err)
	}

	return &RedisCache{
		client: client,
		ttl:    ttl,
	}, nil
}

func (c *RedisCache) Close() error {
	return c.client.Close()
}

// GetRecentChanges returns cached recent changes if available.
func (c *RedisCache) GetRecentChanges(ctx context.Context, timeRange string) ([]model.WorkContext, error) {
	key := fmt.Sprintf("recent_changes:%s", timeRange)
	data, err := c.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("redis get: %w", err)
	}

	var contexts []model.WorkContext
	if err := json.Unmarshal(data, &contexts); err != nil {
		return nil, fmt.Errorf("unmarshaling cached contexts: %w", err)
	}
	return contexts, nil
}

// SetRecentChanges caches recent changes results.
func (c *RedisCache) SetRecentChanges(ctx context.Context, timeRange string, contexts []model.WorkContext) error {
	data, err := json.Marshal(contexts)
	if err != nil {
		return fmt.Errorf("marshaling contexts for cache: %w", err)
	}

	key := fmt.Sprintf("recent_changes:%s", timeRange)
	return c.client.Set(ctx, key, data, c.ttl).Err()
}

// InvalidateRecentChanges clears all recent_changes cache entries.
func (c *RedisCache) InvalidateRecentChanges(ctx context.Context) error {
	iter := c.client.Scan(ctx, 0, "recent_changes:*", 100).Iterator()
	for iter.Next(ctx) {
		c.client.Del(ctx, iter.Val())
	}
	return iter.Err()
}

// Ping checks the Redis connection.
func (c *RedisCache) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}
