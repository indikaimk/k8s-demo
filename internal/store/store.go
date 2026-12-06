package store

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound is returned when a requested item does not exist.
var ErrNotFound = errors.New("item not found")

// Item represents a demo task/note stored by the application.
type Item struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store defines the persistence operations supported by both in-memory and PostgreSQL backends.
type Store interface {
	Mode() string
	List(ctx context.Context) ([]Item, error)
	Create(ctx context.Context, title string) (Item, error)
	Toggle(ctx context.Context, id int64) (Item, error)
	Delete(ctx context.Context, id int64) error
	Ping(ctx context.Context) error
	Close() error
}
