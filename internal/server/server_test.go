package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"k8s-demo/internal/store"
)

func newTestServer() *Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(store.NewMemoryStore(), logger, Info{
		Hostname: "test-pod",
		Version:  "test",
	})
}

func TestHealthAndReadiness(t *testing.T) {
	srv := newTestServer()

	for _, path := range []string{"/healthz", "/readyz"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d, want 200", path, rec.Code)
		}
	}
}

func TestInfoEndpoint(t *testing.T) {
	srv := newTestServer()

	req := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/info returned %d, want 200", rec.Code)
	}

	var got Info
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode info: %v", err)
	}
	if got.Hostname != "test-pod" || got.StorageMode != "in-memory" {
		t.Fatalf("unexpected info: %+v", got)
	}
}

func TestItemsCRUD(t *testing.T) {
	srv := newTestServer()
	h := srv.Handler()

	// Create
	req := httptest.NewRequest(http.MethodPost, "/api/items", bytes.NewBufferString(`{"title":"deploy k3s"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/items returned %d, want 201", rec.Code)
	}

	var created store.Item
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.Title != "deploy k3s" || created.Done {
		t.Fatalf("unexpected created item: %+v", created)
	}

	// Toggle
	req = httptest.NewRequest(http.MethodPatch, "/api/items/1/toggle", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /api/items/1/toggle returned %d, want 200", rec.Code)
	}
	var toggled store.Item
	if err := json.NewDecoder(rec.Body).Decode(&toggled); err != nil {
		t.Fatalf("decode toggled: %v", err)
	}
	if !toggled.Done {
		t.Fatalf("expected item to be marked done")
	}

	// List
	req = httptest.NewRequest(http.MethodGet, "/api/items", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/items returned %d, want 200", rec.Code)
	}
	var items []store.Item
	if err := json.NewDecoder(rec.Body).Decode(&items); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(items) != 1 || !items[0].Done {
		t.Fatalf("unexpected items list: %+v", items)
	}

	// Delete
	req = httptest.NewRequest(http.MethodDelete, "/api/items/1", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /api/items/1 returned %d, want 204", rec.Code)
	}

	// Delete missing -> 404
	req = httptest.NewRequest(http.MethodDelete, "/api/items/1", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("DELETE missing item returned %d, want 404", rec.Code)
	}
}
