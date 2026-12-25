// Package server exposes the state over HTTP: a JSON API, a server-sent
// event stream for the display, and the static frontend.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"kitchen-display/internal/immich"
	"kitchen-display/internal/kiosk"
	"kitchen-display/internal/media"
	"kitchen-display/internal/state"
	"kitchen-display/internal/unsplash"
)

type Config struct {
	WebDir string // built frontend (web/dist)
	Media  *media.Store
	// KioskURL is the Immich Kiosk address the display loads photos from.
	// The photo settings are added to its query string.
	KioskURL string
	// Immich supplies the album, people and tag lists for the control page.
	// Nil when no API key is configured; IDs then have to be typed in.
	Immich *immich.Client
	// Unsplash supplies the nature scenes. Nil when no access key is
	// configured; the display then shows the Immich photos instead.
	Unsplash *unsplash.Client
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
	// photosMu makes a partial photo settings update one step.
	photosMu sync.Mutex
}

// fullState is the single document every page renders from.
type fullState struct {
	Build string `json:"build"`
	// PhotosURL is the Kiosk address with the photo settings applied.
	PhotosURL  string        `json:"photosUrl"`
	Scenes     []state.Scene `json:"scenes"`
	MenuThemes []state.Theme `json:"menuThemes"`
	// NatureReady is false when there is no Unsplash access key.
	NatureReady    bool            `json:"natureReady"`
	NatureSubjects []state.Subject `json:"natureSubjects"`
	state.Snapshot
}

const (
	maxBody = 64 << 10
	// Menu updates can carry base64 images.
	maxMenuBody  = 48 << 20
	maxURLLen    = 2048
	maxThumbnail = 4 << 20
	heartbeat    = 25 * time.Second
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
	mux.HandleFunc("GET /api/widgets/photos", s.getPhotos)
	mux.HandleFunc("PUT /api/widgets/photos", s.putPhotos)
	mux.HandleFunc("PATCH /api/widgets/photos", s.patchPhotos)
	mux.HandleFunc("GET /api/widgets/photos/options", s.getPhotoOptions)
	mux.HandleFunc("GET /api/widgets/photos/defaults", s.getPhotoDefaults)
	mux.HandleFunc("GET /api/widgets/photos/library", s.getPhotoLibrary)
	mux.HandleFunc("GET /api/widgets/photos/thumbnail/{kind}/{id}", s.getPhotoThumbnail)
	mux.HandleFunc("GET /api/widgets/nature", s.getNature)
	mux.HandleFunc("PUT /api/widgets/nature", s.putNature)
	mux.HandleFunc("GET /api/widgets/nature/photos", s.getNaturePhotos)
	mux.HandleFunc("GET /api/widgets/web", s.getWeb)
	mux.HandleFunc("PUT /api/widgets/web", s.putWeb)
	mux.HandleFunc("GET /api/widgets/web/check", s.checkWeb)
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
	snap := s.store.Snapshot()
	return fullState{
		Build:          s.cfg.Build,
		PhotosURL:      s.photosURL(snap.Photos),
		Scenes:         state.Scenes,
		MenuThemes:     state.Themes,
		NatureReady:    s.cfg.Unsplash != nil,
		NatureSubjects: state.Subjects,
		Snapshot:       snap,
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

// photosURL is the address for the photos iframe. KioskURL is checked at
// startup, so a failure here only means a misconfigured test.
func (s *server) photosURL(settings kiosk.Settings) string {
	u, err := kiosk.BuildURL(s.cfg.KioskURL, settings)
	if err != nil {
		return s.cfg.KioskURL
	}
	return u
}

func (s *server) getPhotos(w http.ResponseWriter, r *http.Request) {
	settings := s.store.Snapshot().Photos
	writeJSON(w, http.StatusOK, map[string]any{"url": s.photosURL(settings), "settings": settings})
}

type photosRequest struct {
	Settings *kiosk.Settings `json:"settings"`
}

func readPhotos(w http.ResponseWriter, r *http.Request) (kiosk.Settings, bool) {
	var req photosRequest
	if !readJSON(w, r, &req, maxBody) {
		return nil, false
	}
	if req.Settings == nil {
		writeError(w, http.StatusBadRequest, `"settings" is required`)
		return nil, false
	}
	return *req.Settings, true
}

// putPhotos replaces all photo settings: anything left out goes back to
// Kiosk's own default.
func (s *server) putPhotos(w http.ResponseWriter, r *http.Request) {
	if settings, ok := readPhotos(w, r); ok {
		s.finish(w, s.store.SetPhotos(settings))
	}
}

// patchPhotos changes only the settings in the body. An empty value (null,
// "" or []) puts that setting back to Kiosk's default.
func (s *server) patchPhotos(w http.ResponseWriter, r *http.Request) {
	changes, ok := readPhotos(w, r)
	if !ok {
		return
	}
	s.photosMu.Lock()
	defer s.photosMu.Unlock()
	settings := s.store.Snapshot().Photos
	for param, values := range changes {
		if len(values) == 0 {
			delete(settings, param)
		} else {
			settings[param] = values
		}
	}
	s.finish(w, s.store.SetPhotos(settings))
}

func (s *server) getPhotoOptions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"tabs": kiosk.Tabs})
}

// getPhotoDefaults reports what each setting falls back to when it isn't
// set here: the Kiosk instance's own configuration if it can be read, and
// Kiosk's stock defaults if not.
func (s *server) getPhotoDefaults(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	values, err := kiosk.FetchDefaults(ctx, http.DefaultClient, s.cfg.KioskURL)
	if err != nil {
		log.Printf("kiosk defaults: %v", err)
		values = kiosk.StockDefaults()
	}
	writeJSON(w, http.StatusOK, map[string]any{"fromKiosk": err == nil, "values": values})
}

// photoLibrary is what there is to choose from in Immich. A list that
// couldn't be loaded is empty and has an entry in Errors instead.
type photoLibrary struct {
	Configured bool              `json:"configured"`
	Albums     []immich.Album    `json:"albums"`
	People     []immich.Person   `json:"people"`
	Tags       []immich.Tag      `json:"tags"`
	Errors     map[string]string `json:"errors"`
}

func (s *server) getPhotoLibrary(w http.ResponseWriter, r *http.Request) {
	lib := photoLibrary{
		Albums: []immich.Album{}, People: []immich.Person{}, Tags: []immich.Tag{},
		Errors: map[string]string{},
	}
	client := s.cfg.Immich
	if client == nil {
		writeJSON(w, http.StatusOK, lib)
		return
	}
	lib.Configured = true

	var mu sync.Mutex
	var wg sync.WaitGroup
	load := func(list, permission string, fetch func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fetch(r.Context()); err != nil {
				log.Printf("immich %s: %v", list, err)
				mu.Lock()
				lib.Errors[list] = immichProblem(err, permission)
				mu.Unlock()
			}
		}()
	}
	load("albums", "album.read", func(ctx context.Context) error {
		v, err := client.Albums(ctx)
		if err == nil {
			lib.Albums = v
		}
		return err
	})
	load("people", "person.read", func(ctx context.Context) error {
		v, err := client.People(ctx)
		if err == nil {
			lib.People = v
		}
		return err
	})
	load("tags", "tag.read", func(ctx context.Context) error {
		v, err := client.Tags(ctx)
		if err == nil {
			lib.Tags = v
		}
		return err
	})
	wg.Wait()
	writeJSON(w, http.StatusOK, lib)
}

// immichProblem words a failed Immich call for the control page.
func immichProblem(err error, permission string) string {
	var ie *immich.Error
	if !errors.As(err, &ie) {
		return "Couldn't reach Immich."
	}
	switch ie.Status {
	case http.StatusUnauthorized:
		return "Immich rejected the API key."
	case http.StatusForbidden:
		return "The Immich API key is missing the " + permission + " permission."
	}
	return fmt.Sprintf("Immich answered with an error (HTTP %d).", ie.Status)
}

// getPhotoThumbnail passes an Immich thumbnail through, so the control page
// can show faces and album covers without holding the API key.
func (s *server) getPhotoThumbnail(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), r.PathValue("id")
	client := s.cfg.Immich
	if client == nil || !kiosk.IsID(id) || (kind != "person" && kind != "asset") {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	fetch := client.AssetThumbnail
	if kind == "person" {
		fetch = client.PersonThumbnail
	}
	resp, err := fetch(r.Context(), id)
	if err != nil {
		var ie *immich.Error
		if errors.As(err, &ie) && ie.Status == http.StatusNotFound {
			writeError(w, http.StatusNotFound, "not found")
		} else {
			writeError(w, http.StatusBadGateway, "could not load the thumbnail from Immich")
		}
		return
	}
	defer resp.Body.Close()
	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		writeError(w, http.StatusBadGateway, "Immich did not return an image")
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	io.Copy(w, io.LimitReader(resp.Body, maxThumbnail))
}

func (s *server) getNature(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Nature)
}

// putNature updates the nature settings. Fields left out are unchanged.
func (s *server) putNature(w http.ResponseWriter, r *http.Request) {
	var patch state.NaturePatch
	if readJSON(w, r, &patch, maxBody) {
		s.finish(w, s.store.UpdateNature(patch))
	}
}

// getNaturePhotos lists photos of the current subject for the display to show.
func (s *server) getNaturePhotos(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Unsplash == nil {
		writeError(w, http.StatusServiceUnavailable, "the display server has no Unsplash access key (UNSPLASH_ACCESS_KEY)")
		return
	}
	orientation := "portrait"
	if r.URL.Query().Get("orientation") == "landscape" {
		orientation = "landscape"
	}
	subject, _ := state.FindSubject(s.store.Snapshot().Nature.Subject)
	photos, err := s.cfg.Unsplash.Photos(r.Context(), subject.Query, orientation)
	if err != nil {
		log.Printf("nature photos: %v", err)
		writeError(w, http.StatusBadGateway, unsplashProblem(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"photos": photos})
}

// unsplashProblem words a failed Unsplash call for the control page.
func unsplashProblem(err error) string {
	var ue *unsplash.Error
	if !errors.As(err, &ue) {
		return "couldn't get photos from Unsplash"
	}
	switch ue.Status {
	case http.StatusUnauthorized:
		return "Unsplash rejected the access key"
	case http.StatusForbidden, http.StatusTooManyRequests:
		return "Unsplash refused the request, most likely because this hour's request limit is used up"
	}
	return fmt.Sprintf("Unsplash answered with an error (HTTP %d)", ue.Status)
}

func (s *server) getWeather(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Weather)
}

// finish answers a mutation with the resulting state.
func (s *server) finish(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, state.ErrUnknownScene),
		errors.Is(err, state.ErrUnknownTheme),
		errors.Is(err, state.ErrTooManyImages),
		errors.Is(err, state.ErrUnknownSubject),
		errors.Is(err, state.ErrInvalidWebURL),
		errors.Is(err, state.ErrNatureSeconds),
		errors.Is(err, kiosk.ErrInvalid):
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
