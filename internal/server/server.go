// Package server exposes the state over HTTP: a JSON API, a server-sent
// event stream for the display, and the static frontend.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"kitchen-display/internal/state"
)

type Config struct {
	WebDir         string // built frontend (web/dist)
	ImmichFrameURL string
	// Build identifies this server process. Pages reload themselves when it
	// changes, so a redeploy reaches the display without touching it.
	Build string
}

type server struct {
	store *state.Store
	cfg   Config
}

// fullState is the single document every page renders from.
type fullState struct {
	Build          string        `json:"build"`
	ImmichFrameURL string        `json:"immichFrameUrl"`
	Scenes         []state.Scene `json:"scenes"`
	state.Snapshot
}

const (
	maxBody   = 64 << 10
	heartbeat = 25 * time.Second
)

func New(store *state.Store, cfg Config) http.Handler {
	s := &server{store: store, cfg: cfg}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/state", s.getState)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("PUT /api/scene", s.putScene)
	mux.HandleFunc("DELETE /api/scene", s.deleteScene)
	mux.HandleFunc("PUT /api/scene/base", s.putBaseScene)
	mux.HandleFunc("GET /api/widgets/menu", s.getMenu)
	mux.HandleFunc("PUT /api/widgets/menu", s.putMenu)
	mux.HandleFunc("GET /api/widgets/weather", s.getWeather)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})

	mux.HandleFunc("GET /control", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(cfg.WebDir, "control.html"))
	})
	files := http.FileServer(http.Dir(cfg.WebDir))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Asset filenames are content-hashed; only the HTML must revalidate.
		if !strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	}))
	return mux
}

func (s *server) full() fullState {
	return fullState{
		Build:          s.cfg.Build,
		ImmichFrameURL: s.cfg.ImmichFrameURL,
		Scenes:         state.Scenes,
		Snapshot:       s.store.Snapshot(),
	}
}

func (s *server) getState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.full())
}

// events streams the full state: once on connect, then after every change.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")

	changed, cancel := s.store.Subscribe()
	defer cancel()
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()

	send := func() bool {
		data, err := json.Marshal(s.full())
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send() {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-changed:
			if !send() {
				return
			}
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

type sceneRequest struct {
	Scene string `json:"scene"`
	// TTL in seconds; 0 or omitted keeps the override until it is cleared.
	TTL    int    `json:"ttl"`
	Source string `json:"source"`
}

func (s *server) putScene(w http.ResponseWriter, r *http.Request) {
	var req sceneRequest
	if !readJSON(w, r, &req) {
		return
	}
	if req.TTL < 0 {
		writeError(w, http.StatusBadRequest, "ttl must not be negative")
		return
	}
	if req.Source == "" {
		req.Source = "api"
	}
	s.finish(w, s.store.SetOverride(req.Scene, req.Source, time.Duration(req.TTL)*time.Second))
}

func (s *server) deleteScene(w http.ResponseWriter, r *http.Request) {
	s.finish(w, s.store.ClearOverride())
}

func (s *server) putBaseScene(w http.ResponseWriter, r *http.Request) {
	var req sceneRequest
	if !readJSON(w, r, &req) {
		return
	}
	s.finish(w, s.store.SetBase(req.Scene))
}

func (s *server) getMenu(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Menu)
}

func (s *server) putMenu(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	s.finish(w, s.store.SetMenu(strings.TrimSpace(req.Title), req.Text))
}

func (s *server) getWeather(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Weather)
}

// finish answers a mutation with the resulting state.
func (s *server) finish(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, state.ErrUnknownScene):
		writeError(w, http.StatusBadRequest, "unknown scene")
		return
	case err != nil:
		// The change is live in memory; it just won't survive a restart.
		log.Printf("state not persisted: %v", err)
	}
	writeJSON(w, http.StatusOK, s.full())
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
