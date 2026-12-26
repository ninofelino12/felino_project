package db

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Doc struct {
	ID        int64
	Title     string
	Content   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Store struct {
	pool *pgxpool.Pool
}

func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("creating pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging: %w", err)
	}
	return pool, nil
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

func (s *Store) List(ctx context.Context) ([]Doc, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, title, content, created_at, updated_at
		 FROM public.markdown
		 ORDER BY updated_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("listing markdown: %w", err)
	}
	defer rows.Close()
	var out []Doc
	for rows.Next() {
		var d Doc
		if err := rows.Scan(&d.ID, &d.Title, &d.Content, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning markdown: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) Get(ctx context.Context, id int64) (Doc, error) {
	var d Doc
	err := s.pool.QueryRow(ctx,
		`SELECT id, title, content, created_at, updated_at
		 FROM public.markdown WHERE id = $1`, id).
		Scan(&d.ID, &d.Title, &d.Content, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return Doc{}, fmt.Errorf("getting markdown %d: %w", id, err)
	}
	return d, nil
}

func (s *Store) Search(ctx context.Context, q string) ([]Doc, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return s.List(ctx)
	}
	pat := "%" + q + "%"
	rows, err := s.pool.Query(ctx,
		`SELECT id, title, content, created_at, updated_at
		 FROM public.markdown
		 WHERE title ILIKE $1 OR content ILIKE $1
		 ORDER BY updated_at DESC, id DESC`, pat)
	if err != nil {
		return nil, fmt.Errorf("searching markdown: %w", err)
	}
	defer rows.Close()
	var out []Doc
	for rows.Next() {
		var d Doc
		if err := rows.Scan(&d.ID, &d.Title, &d.Content, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning markdown: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}