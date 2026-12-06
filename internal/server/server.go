package server

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"k8s-demo/internal/store"
)

//go:embed web/index.html
var webFS embed.FS

// Info holds Kubernetes downward-API and runtime metadata for /api/info.
type Info struct {
	Hostname    string `json:"hostname"`
	NodeName    string `json:"nodeName"`
	PodIP       string `json:"podIP"`
	Namespace   string `json:"namespace"`
	StorageMode string `json:"storageMode"`
	Version     string `json:"version"`
	Uptime      string `json:"uptime"`
	Requests    int64  `json:"requests"`
}

// Server wraps the HTTP mux, store, and runtime metadata.
type Server struct {
	store     store.Store
	logger    *slog.Logger
	info      Info
	startedAt time.Time
	requests  atomic.Int64
	mux       *http.ServeMux
}

// New constructs a configured Server with all routes registered.
func New(st store.Store, logger *slog.Logger, info Info) *Server {
	s := &Server{
		store:     st,
		logger:    logger,
		info:      info,
		startedAt: time.Now(),
		mux:       http.NewServeMux(),
	}
	s.info.StorageMode = st.Mode()
	s.routes()
	return s
}

// Handler returns the root http.Handler wrapped with request counting and logging.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.requests.Add(1)
		start := time.Now()
		s.mux.ServeHTTP(w, r)
		// Skip noisy probe logs unless debugging.
		if r.URL.Path != "/healthz" && r.URL.Path != "/readyz" {
			s.logger.Info("http request",
				"method", r.Method,
				"path", r.URL.Path,
				"duration", time.Since(start).String(),
			)
		}
	})
}

func (s *Server) routes() {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServer(http.FS(sub)))

	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /readyz", s.handleReadyz)
	s.mux.HandleFunc("GET /api/info", s.handleInfo)
	s.mux.HandleFunc("GET /api/items", s.handleListItems)
	s.mux.HandleFunc("POST /api/items", s.handleCreateItem)
	s.mux.HandleFunc("PATCH /api/items/{id}/toggle", s.handleToggleItem)
	s.mux.HandleFunc("DELETE /api/items/{id}", s.handleDeleteItem)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.store.Ping(ctx); err != nil {
		s.logger.Error("readiness check failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "not ready",
			"error":  err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ready",
		"mode":   s.store.Mode(),
	})
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	out := s.info
	out.Uptime = time.Since(s.startedAt).Round(time.Second).String()
	out.Requests = s.requests.Load()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleListItems(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.List(r.Context())
	if err != nil {
		s.logger.Error("list items failed", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to list items")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		writeError(w, http.StatusBadRequest, "title is required")
		return
	}

	item, err := s.store.Create(r.Context(), title)
	if err != nil {
		s.logger.Error("create item failed", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to create item")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleToggleItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid item id")
		return
	}

	item, err := s.store.Toggle(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "item not found")
		return
	}
	if err != nil {
		s.logger.Error("toggle item failed", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to toggle item")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid item id")
		return
	}

	err = s.store.Delete(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "item not found")
		return
	}
	if err != nil {
		s.logger.Error("delete item failed", "err", err)
		writeError(w, http.StatusInternalServerError, "failed to delete item")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
