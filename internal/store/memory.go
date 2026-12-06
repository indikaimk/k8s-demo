package store

import (
	"context"
	"slices"
	"sync"
	"time"
)

// MemoryStore is a thread-safe in-memory implementation of Store for stateless deployments.
type MemoryStore struct {
	mu     sync.RWMutex
	nextID int64
	items  []Item
}

// NewMemoryStore creates an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		nextID: 1,
		items:  make([]Item, 0),
	}
}

func (m *MemoryStore) Mode() string {
	return "in-memory"
}

func (m *MemoryStore) List(_ context.Context) ([]Item, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]Item, len(m.items))
	copy(out, m.items)
	// Return newest first to match PostgreSQL ordering.
	slices.Reverse(out)
	return out, nil
}

func (m *MemoryStore) Create(_ context.Context, title string) (Item, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	item := Item{
		ID:        m.nextID,
		Title:     title,
		Done:      false,
		CreatedAt: time.Now().UTC(),
	}
	m.nextID++
	m.items = append(m.items, item)
	return item, nil
}

func (m *MemoryStore) Toggle(_ context.Context, id int64) (Item, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.items {
		if m.items[i].ID == id {
			m.items[i].Done = !m.items[i].Done
			return m.items[i], nil
		}
	}
	return Item{}, ErrNotFound
}

func (m *MemoryStore) Delete(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.items {
		if m.items[i].ID == id {
			m.items = append(m.items[:i], m.items[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func (m *MemoryStore) Ping(_ context.Context) error {
	return nil
}

func (m *MemoryStore) Close() error {
	return nil
}
