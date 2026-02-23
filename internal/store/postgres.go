package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/shared-context/mcp-server/internal/model"
)

// PostgresStore handles all structured data persistence.
type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(dsn string) (*PostgresStore, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("opening postgres connection: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("pinging postgres: %w", err)
	}

	return &PostgresStore{db: db}, nil
}

func (s *PostgresStore) Close() error {
	return s.db.Close()
}

// Insert stores a WorkContext row in Postgres.
func (s *PostgresStore) Insert(ctx context.Context, wc *model.WorkContext) error {
	tagsJSON, err := wc.TagsJSON()
	if err != nil {
		return fmt.Errorf("marshaling tags: %w", err)
	}
	filesJSON, err := wc.FilesJSON()
	if err != nil {
		return fmt.Errorf("marshaling files: %w", err)
	}

	query := `
		INSERT INTO work_context (id, author, summary, details, tags, files, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err = s.db.ExecContext(ctx, query,
		wc.ID, wc.Author, wc.Summary, wc.Details,
		tagsJSON, filesJSON, wc.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("inserting work context: %w", err)
	}
	return nil
}

// GetByID retrieves a single WorkContext by its UUID.
func (s *PostgresStore) GetByID(ctx context.Context, id uuid.UUID) (*model.WorkContext, error) {
	query := `
		SELECT id, author, summary, details, tags, files, created_at
		FROM work_context
		WHERE id = $1
	`
	row := s.db.QueryRowContext(ctx, query, id)
	return scanWorkContext(row)
}

// GetByIDs retrieves multiple WorkContexts by their UUIDs, preserving order.
func (s *PostgresStore) GetByIDs(ctx context.Context, ids []uuid.UUID) ([]model.WorkContext, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	// Build parameterized query
	query := `SELECT id, author, summary, details, tags, files, created_at FROM work_context WHERE id = ANY($1)`
	uuidStrs := make([]string, len(ids))
	for i, id := range ids {
		uuidStrs[i] = id.String()
	}

	rows, err := s.db.QueryContext(ctx, query, pqStringArray(uuidStrs))
	if err != nil {
		return nil, fmt.Errorf("querying work contexts by ids: %w", err)
	}
	defer rows.Close()

	// Index results by ID for ordered return
	byID := make(map[uuid.UUID]model.WorkContext)
	for rows.Next() {
		wc, err := scanWorkContextFromRows(rows)
		if err != nil {
			return nil, err
		}
		byID[wc.ID] = *wc
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rows: %w", err)
	}

	// Return in requested order
	result := make([]model.WorkContext, 0, len(ids))
	for _, id := range ids {
		if wc, ok := byID[id]; ok {
			result = append(result, wc)
		}
	}
	return result, nil
}

// GetRecent retrieves work contexts created after the given time.
func (s *PostgresStore) GetRecent(ctx context.Context, since time.Time, limit int) ([]model.WorkContext, error) {
	query := `
		SELECT id, author, summary, details, tags, files, created_at
		FROM work_context
		WHERE created_at >= $1
		ORDER BY created_at DESC
		LIMIT $2
	`
	rows, err := s.db.QueryContext(ctx, query, since, limit)
	if err != nil {
		return nil, fmt.Errorf("querying recent contexts: %w", err)
	}
	defer rows.Close()

	var results []model.WorkContext
	for rows.Next() {
		wc, err := scanWorkContextFromRows(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, *wc)
	}
	return results, rows.Err()
}

// GetRecentByTags retrieves work contexts with specific tags created after the given time.
func (s *PostgresStore) GetRecentByTags(ctx context.Context, tags []string, since time.Time, limit int) ([]model.WorkContext, error) {
	query := `
		SELECT id, author, summary, details, tags, files, created_at
		FROM work_context
		WHERE created_at >= $1
		AND tags ?| $2
		ORDER BY created_at DESC
		LIMIT $3
	`
	rows, err := s.db.QueryContext(ctx, query, since, pqStringArray(tags), limit)
	if err != nil {
		return nil, fmt.Errorf("querying recent contexts by tags: %w", err)
	}
	defer rows.Close()

	var results []model.WorkContext
	for rows.Next() {
		wc, err := scanWorkContextFromRows(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, *wc)
	}
	return results, rows.Err()
}

// Ping checks the database connection.
func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// scanWorkContext scans a single row into a WorkContext.
func scanWorkContext(row *sql.Row) (*model.WorkContext, error) {
	var wc model.WorkContext
	var tagsJSON, filesJSON []byte

	err := row.Scan(&wc.ID, &wc.Author, &wc.Summary, &wc.Details, &tagsJSON, &filesJSON, &wc.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("scanning work context: %w", err)
	}

	if err := json.Unmarshal(tagsJSON, &wc.Tags); err != nil {
		return nil, fmt.Errorf("unmarshaling tags: %w", err)
	}
	if err := json.Unmarshal(filesJSON, &wc.Files); err != nil {
		return nil, fmt.Errorf("unmarshaling files: %w", err)
	}

	return &wc, nil
}

// scanWorkContextFromRows scans the current row of sql.Rows into a WorkContext.
func scanWorkContextFromRows(rows *sql.Rows) (*model.WorkContext, error) {
	var wc model.WorkContext
	var tagsJSON, filesJSON []byte

	err := rows.Scan(&wc.ID, &wc.Author, &wc.Summary, &wc.Details, &tagsJSON, &filesJSON, &wc.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("scanning work context row: %w", err)
	}

	if err := json.Unmarshal(tagsJSON, &wc.Tags); err != nil {
		return nil, fmt.Errorf("unmarshaling tags: %w", err)
	}
	if err := json.Unmarshal(filesJSON, &wc.Files); err != nil {
		return nil, fmt.Errorf("unmarshaling files: %w", err)
	}

	return &wc, nil
}

// pqStringArray is a helper to pass string slices as Postgres array parameters.
type pqStringArray []string

// Value implements driver.Valuer for Postgres array encoding.
func (a pqStringArray) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}
	return "{" + joinStrings(a) + "}", nil
}

func joinStrings(ss []string) string {
	if len(ss) == 0 {
		return ""
	}
	result := `"` + ss[0] + `"`
	for _, s := range ss[1:] {
		result += `,"` + s + `"`
	}
	return result
}
