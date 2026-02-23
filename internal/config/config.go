package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Server    ServerConfig
	Postgres  PostgresConfig
	Qdrant    QdrantConfig
	Redis     RedisConfig
	Embedding EmbeddingConfig
	Auth      AuthConfig
}

type ServerConfig struct {
	Port            int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
}

type PostgresConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
	SSLMode  string
}

func (p PostgresConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		p.Host, p.Port, p.User, p.Password, p.DBName, p.SSLMode,
	)
}

type QdrantConfig struct {
	Host       string
	Port       int
	Collection string
}

func (q QdrantConfig) Addr() string {
	return fmt.Sprintf("%s:%d", q.Host, q.Port)
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
	TTL      time.Duration
}

type EmbeddingConfig struct {
	Provider string // "openai"
	APIKey   string
	Model    string
	Dimension int
}

type AuthConfig struct {
	APIKeys []string
}

func Load() (*Config, error) {
	cfg := &Config{
		Server: ServerConfig{
			Port:            envInt("SERVER_PORT", 8080),
			ReadTimeout:     envDuration("SERVER_READ_TIMEOUT", 30*time.Second),
			WriteTimeout:    envDuration("SERVER_WRITE_TIMEOUT", 30*time.Second),
			ShutdownTimeout: envDuration("SERVER_SHUTDOWN_TIMEOUT", 10*time.Second),
		},
		Postgres: PostgresConfig{
			Host:     envStr("POSTGRES_HOST", "localhost"),
			Port:     envInt("POSTGRES_PORT", 5432),
			User:     envStr("POSTGRES_USER", "mcp"),
			Password: envStr("POSTGRES_PASSWORD", "mcp_secret"),
			DBName:   envStr("POSTGRES_DB", "shared_context"),
			SSLMode:  envStr("POSTGRES_SSLMODE", "disable"),
		},
		Qdrant: QdrantConfig{
			Host:       envStr("QDRANT_HOST", "localhost"),
			Port:       envInt("QDRANT_GRPC_PORT", 6334),
			Collection: envStr("QDRANT_COLLECTION", "work_context"),
		},
		Redis: RedisConfig{
			Addr:     envStr("REDIS_ADDR", "localhost:6379"),
			Password: envStr("REDIS_PASSWORD", ""),
			DB:       envInt("REDIS_DB", 0),
			TTL:      envDuration("REDIS_TTL", 5*time.Minute),
		},
		Embedding: EmbeddingConfig{
			Provider:  envStr("EMBEDDING_PROVIDER", "openai"),
			APIKey:    envStr("OPENAI_API_KEY", ""),
			Model:     envStr("EMBEDDING_MODEL", "text-embedding-3-small"),
			Dimension: envInt("EMBEDDING_DIMENSION", 1536),
		},
		Auth: AuthConfig{
			APIKeys: envStrSlice("API_KEYS"),
		},
	}

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("config validation: %w", err)
	}

	return cfg, nil
}

func (c *Config) validate() error {
	if c.Embedding.APIKey == "" {
		return fmt.Errorf("OPENAI_API_KEY is required")
	}
	if len(c.Auth.APIKeys) == 0 {
		return fmt.Errorf("API_KEYS is required (comma-separated)")
	}
	return nil
}

func envStr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

func envStrSlice(key string) []string {
	v := os.Getenv(key)
	if v == "" {
		return nil
	}
	var result []string
	for _, s := range splitAndTrim(v, ',') {
		if s != "" {
			result = append(result, s)
		}
	}
	return result
}

func splitAndTrim(s string, sep byte) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == sep {
			part := trimSpace(s[start:i])
			parts = append(parts, part)
			start = i + 1
		}
	}
	parts = append(parts, trimSpace(s[start:]))
	return parts
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && s[start] == ' ' {
		start++
	}
	for end > start && s[end-1] == ' ' {
		end--
	}
	return s[start:end]
}
