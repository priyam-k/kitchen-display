// Package server exposes the state over HTTP: a JSON API, a server-sent
// event stream for the display, and the static frontend.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"kitchen-display/internal/media"
	"kitchen-display/internal/state"
)

type Config struct {
	WebDir         string // built frontend (web/dist)
	Media          *media.Store
	ImmichFrameURL string
	// Build identifies this server process. Pages reload themselves when it
	// changes, so a redeploy reaches the display without touching it.
	Build string
}

type server struct {
	store *state.Store
	cfg   Config
	// menuMu serializes menu updates, so pruning unreferenced uploads can't
	// race with another request that has just stored one.
	menuMu sync.Mutex
}

// fullState is the single document every page renders from.
type fullState struct {
	Build          string        `json:"build"`
	ImmichFrameURL string        `json:"immichFrameUrl"`
	Scenes         []state.Scene `json:"scenes"`
	MenuThemes     []state.Theme `json:"menuThemes"`
	state.Snapshot
}

const (
	maxBody = 64 << 10
	// Menu updates can carry base64 images.
	maxMenuBody = 48 << 20
	maxURLLen   = 2048
	heartbeat   = 25 * time.Second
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
	mux.Handle("GET "+media.URLPrefix, cfg.Media.Handler())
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
		MenuThemes:     state.Themes,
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
	if !readJSON(w, r, &req, maxBody) {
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
	if !readJSON(w, r, &req, maxBody) {
		return
	}
	s.finish(w, s.store.SetBase(req.Scene))
}

func (s *server) getMenu(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Menu)
}

// putMenu updates the menu. Fields left out of the body are unchanged.
// Images replace the whole list; each entry is an http(s) URL, a base64
// data: URI (stored and swapped for its /media/ path), or the /media/ path
// of an image uploaded earlier.
func (s *server) putMenu(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title  *string   `json:"title"`
		Text   *string   `json:"text"`
		Theme  *string   `json:"theme"`
		Images *[]string `json:"images"`
	}
	if !readJSON(w, r, &req, maxMenuBody) {
		return
	}
	patch := state.MenuPatch{Title: req.Title, Text: req.Text, Theme: req.Theme}
	if patch.Title != nil {
		t := strings.TrimSpace(*patch.Title)
		patch.Title = &t
	}
	// Check what can be checked before storing any uploads.
	if patch.Theme != nil && !state.ValidTheme(*patch.Theme) {
		s.finish(w, state.ErrUnknownTheme)
		return
	}
	if req.Images != nil && len(*req.Images) > state.MaxMenuImages {
		s.finish(w, state.ErrTooManyImages)
		return
	}

	s.menuMu.Lock()
	defer s.menuMu.Unlock()
	if req.Images != nil {
		images := make([]string, 0, len(*req.Images))
		for i, entry := range *req.Images {
			resolved, err := s.resolveImage(strings.TrimSpace(entry))
			if errors.Is(err, media.ErrInvalid) {
				reason := strings.TrimPrefix(err.Error(), media.ErrInvalid.Error()+": ")
				writeError(w, http.StatusBadRequest, fmt.Sprintf("Image %d: %s", i+1, reason))
				return
			} else if err != nil {
				log.Printf("store image: %v", err)
				writeError(w, http.StatusInternalServerError, "could not store the image")
				return
			}
			images = append(images, resolved)
		}
		patch.Images = &images
	}
	err := s.store.UpdateMenu(patch)
	s.cfg.Media.Prune(s.store.Snapshot().Menu.Images)
	s.finish(w, err)
}

func (s *server) resolveImage(entry string) (string, error) {
	switch {
	case strings.HasPrefix(entry, "data:"):
		return s.cfg.Media.SaveDataURI(entry)
	case strings.HasPrefix(entry, media.URLPrefix):
		if !s.cfg.Media.Has(entry) {
			return "", fmt.Errorf("%w: no such uploaded image", media.ErrInvalid)
		}
		return entry, nil
	}
	u, err := url.Parse(entry)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(entry) > maxURLLen {
		return "", fmt.Errorf("%w: must be an http(s) URL or a base64 data URI", media.ErrInvalid)
	}
	return entry, nil
}

func (s *server) getWeather(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Weather)
}

// finish answers a mutation with the resulting state.
func (s *server) finish(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, state.ErrUnknownScene),
		errors.Is(err, state.ErrUnknownTheme),
		errors.Is(err, state.ErrTooManyImages):
		writeError(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		// The change is live in memory; it just won't survive a restart.
		log.Printf("state not persisted: %v", err)
	}
	writeJSON(w, http.StatusOK, s.full())
}

func readJSON(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body is too large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
		}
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
