package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore implements Store backed by PostgreSQL using pgxpool.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// Connect opens a connection pool to PostgreSQL and verifies connectivity with Ping.
func Connect(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	databaseURL = strings.TrimSpace(databaseURL)
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is empty")
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(pingCtx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return &PostgresStore{pool: pool}, nil
}

// Close closes the underlying connection pool.
func (s *PostgresStore) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}

// List returns all notes ordered newest first.
func (s *PostgresStore) List(ctx context.Context) ([]Note, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, COALESCE(title, ''), COALESCE(content, ''), created_at, updated_at
		FROM public.markdown
		ORDER BY updated_at DESC, id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list notes: %w", err)
	}
	defer rows.Close()

	return scanNotes(rows)
}

// Get returns a single note by id.
func (s *PostgresStore) Get(ctx context.Context, id string) (Note, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id::text, COALESCE(title, ''), COALESCE(content, ''), created_at, updated_at
		FROM public.markdown
		WHERE id::text = $1
	`, strings.TrimSpace(id))

	note, err := scanNote(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Note{}, ErrNotFound
		}
		return Note{}, fmt.Errorf("get note %q: %w", id, err)
	}
	return note, nil
}

// Search returns notes where title or content matches query (case-insensitive substring).
// An empty query returns all notes.
func (s *PostgresStore) Search(ctx context.Context, query string) ([]Note, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return s.List(ctx)
	}

	pattern := "%" + escapeLike(query) + "%"
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, COALESCE(title, ''), COALESCE(content, ''), created_at, updated_at
		FROM public.markdown
		WHERE COALESCE(title, '') ILIKE $1 ESCAPE '\'
		   OR COALESCE(content, '') ILIKE $1 ESCAPE '\'
		ORDER BY updated_at DESC, id DESC
	`, pattern)
	if err != nil {
		return nil, fmt.Errorf("search notes: %w", err)
	}
	defer rows.Close()

	return scanNotes(rows)
}

// Create inserts a new note into public.markdown and returns the saved row.
func (s *PostgresStore) Create(ctx context.Context, title, content string) (Note, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Note{}, errors.New("title cannot be empty")
	}

	row := s.pool.QueryRow(ctx, `
		INSERT INTO public.markdown (title, content, created_at, updated_at)
		VALUES ($1, $2, NOW(), NOW())
		RETURNING id::text, COALESCE(title, ''), COALESCE(content, ''), created_at, updated_at
	`, title, content)

	note, err := scanNote(row)
	if err != nil {
		return Note{}, fmt.Errorf("create note: %w", err)
	}
	return note, nil
}

// Update updates an existing note's title and content and returns the updated row.
func (s *PostgresStore) Update(ctx context.Context, id, title, content string) (Note, error) {
	id = strings.TrimSpace(id)
	title = strings.TrimSpace(title)
	if id == "" {
		return Note{}, errors.New("note id cannot be empty")
	}
	if title == "" {
		return Note{}, errors.New("title cannot be empty")
	}

	row := s.pool.QueryRow(ctx, `
		UPDATE public.markdown
		SET title = $1, content = $2, updated_at = NOW()
		WHERE id::text = $3
		RETURNING id::text, COALESCE(title, ''), COALESCE(content, ''), created_at, updated_at
	`, title, content, id)

	note, err := scanNote(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Note{}, ErrNotFound
		}
		return Note{}, fmt.Errorf("update note %q: %w", id, err)
	}
	return note, nil
}

func scanNote(row pgx.Row) (Note, error) {
	var n Note
	err := row.Scan(&n.ID, &n.Title, &n.Content, &n.CreatedAt, &n.UpdatedAt)
	return n, err
}

func scanNotes(rows pgx.Rows) ([]Note, error) {
	notes := make([]Note, 0)
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.Title, &n.Content, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan note: %w", err)
		}
		notes = append(notes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate notes: %w", err)
	}
	return notes, nil
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
