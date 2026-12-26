package db

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound is returned when a requested note does not exist.
var ErrNotFound = errors.New("note not found")

// Note represents a row in public.markdown.
type Note struct {
	ID        string
	Title     string
	Content   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Store defines the persistence operations required by the application.
type Store interface {
	List(ctx context.Context) ([]Note, error)
	Get(ctx context.Context, id string) (Note, error)
	Search(ctx context.Context, query string) ([]Note, error)
	Create(ctx context.Context, title, content string) (Note, error)
	Update(ctx context.Context, id, title, content string) (Note, error)
	Close()
}
