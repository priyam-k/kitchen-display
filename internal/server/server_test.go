package server

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kitchen-display/internal/immich"
	"kitchen-display/internal/media"
	"kitchen-display/internal/state"
	"kitchen-display/internal/unsplash"
)

func setup(t *testing.T) (*httptest.Server, *state.Store) {
	t.Helper()
	store, err := state.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(store, Config{
		WebDir:   t.TempDir(),
		Media:    media.New(t.TempDir()),
		KioskURL: "http://kiosk:3000",
		Build:    "b1",
	}))
	t.Cleanup(srv.Close)
	return srv, store
}

func do(t *testing.T, method, url, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestSceneLifecycle(t *testing.T) {
	srv, _ := setup(t)

	code, st := do(t, "GET", srv.URL+"/api/state", "")
	if code != 200 || st["scene"] != "photos" || st["build"] != "b1" || st["photosUrl"] != "http://kiosk:3000/" {
		t.Fatalf("state = %d %v", code, st)
	}
	if scenes, _ := st["scenes"].([]any); len(scenes) != len(state.Scenes) {
		t.Fatalf("scenes = %v", st["scenes"])
	}

	code, st = do(t, "PUT", srv.URL+"/api/scene", `{"scene":"board","ttl":60}`)
	if code != 200 || st["scene"] != "board" || st["base"] != "photos" {
		t.Fatalf("override = %d %v", code, st)
	}
	if o, _ := st["override"].(map[string]any); o["expiresAt"] == nil || o["source"] != "api" {
		t.Fatalf("override body = %v", st["override"])
	}

	code, st = do(t, "PUT", srv.URL+"/api/scene/base", `{"scene":"photos-weather"}`)
	if code != 200 || st["scene"] != "board" || st["base"] != "photos-weather" {
		t.Fatalf("base = %d %v", code, st)
	}

	code, st = do(t, "DELETE", srv.URL+"/api/scene", "")
	if code != 200 || st["scene"] != "photos-weather" || st["override"] != nil {
		t.Fatalf("clear = %d %v", code, st)
	}
}

func TestBadRequests(t *testing.T) {
	srv, _ := setup(t)
	for _, c := range []struct{ method, path, body string }{
		{"PUT", "/api/scene", `{"scene":"nope"}`},
		{"PUT", "/api/scene", `{"scene":"board","ttl":-1}`},
		{"PUT", "/api/scene", `not json`},
		{"PUT", "/api/scene/base", `{"scene":""}`},
	} {
		if code, _ := do(t, c.method, srv.URL+c.path, c.body); code != 400 {
			t.Errorf("%s %s %s = %d, want 400", c.method, c.path, c.body, code)
		}
	}
	if code, body := do(t, "GET", srv.URL+"/api/nope", ""); code != 404 || body["error"] == nil {
		t.Errorf("unknown api route = %d %v", code, body)
	}
}

func TestMenu(t *testing.T) {
	srv, _ := setup(t)
	code, st := do(t, "PUT", srv.URL+"/api/widgets/menu", `{"title":" Dinner ","text":"# Mains\nDal - with rice"}`)
	if code != 200 {
		t.Fatalf("put = %d", code)
	}
	menu := st["menu"].(map[string]any)
	if menu["title"] != "Dinner" || len(menu["sections"].([]any)) != 1 || menu["theme"] != "classic" {
		t.Fatalf("menu = %v", menu)
	}
	if themes, _ := st["menuThemes"].([]any); len(themes) != len(state.Themes) {
		t.Fatalf("menuThemes = %v", st["menuThemes"])
	}

	// A partial update leaves the other fields alone.
	code, st = do(t, "PUT", srv.URL+"/api/widgets/menu", `{"theme":"noir"}`)
	menu = st["menu"].(map[string]any)
	if code != 200 || menu["theme"] != "noir" || menu["title"] != "Dinner" {
		t.Fatalf("theme update = %d %v", code, menu)
	}
	if code, m := do(t, "GET", srv.URL+"/api/widgets/menu", ""); code != 200 || m["theme"] != "noir" {
		t.Fatalf("get = %d %v", code, m)
	}
	if code, _ := do(t, "PUT", srv.URL+"/api/widgets/menu", `{"theme":"neon"}`); code != 400 {
		t.Fatalf("bad theme = %d", code)
	}
}

func pngDataURI(t *testing.T, size int) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, size, size))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func menuImages(t *testing.T, st map[string]any) []string {
	t.Helper()
	var out []string
	for _, v := range st["menu"].(map[string]any)["images"].([]any) {
		out = append(out, v.(string))
	}
	return out
}

func TestMenuImages(t *testing.T) {
	srv, _ := setup(t)
	put := func(images ...string) (int, map[string]any) {
		if images == nil {
			images = []string{} // an empty list clears; null would mean "unchanged"
		}
		body, _ := json.Marshal(map[string]any{"images": images})
		return do(t, "PUT", srv.URL+"/api/widgets/menu", string(body))
	}
	status := func(path string) int {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	code, st := put("https://example.com/dal.jpg", pngDataURI(t, 2))
	if code != 200 {
		t.Fatalf("put = %d %v", code, st)
	}
	images := menuImages(t, st)
	if len(images) != 2 || images[0] != "https://example.com/dal.jpg" || !strings.HasPrefix(images[1], "/media/") {
		t.Fatalf("images = %v", images)
	}
	uploaded := images[1]
	if status(uploaded) != 200 {
		t.Fatal("uploaded image is not served")
	}

	// Keeping an upload by its path works; dropping it deletes the file.
	if code, st = put(uploaded); code != 200 || len(menuImages(t, st)) != 1 {
		t.Fatalf("keep = %d %v", code, st)
	}
	if code, st = put(); code != 200 || len(menuImages(t, st)) != 0 {
		t.Fatalf("clear = %d %v", code, st)
	}
	if status(uploaded) != 404 {
		t.Fatal("dropped image was not pruned")
	}

	for name, entry := range map[string]string{
		"gone upload": uploaded,
		"bad scheme":  "ftp://example.com/a.jpg",
		"not a url":   "dal.jpg",
		"not image":   "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("hello")),
	} {
		if code, _ := put(entry); code != 400 {
			t.Errorf("%s = %d, want 400", name, code)
		}
	}
	many := make([]string, state.MaxMenuImages+1)
	for i := range many {
		many[i] = "https://example.com/a.jpg"
	}
	if code, _ := put(many...); code != 400 {
		t.Errorf("too many = %d, want 400", code)
	}
}

func TestEventsStream(t *testing.T) {
	srv, store := setup(t)
	resp, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type = %q", ct)
	}

	scenes := make(chan string, 4)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				var st struct{ Scene string }
				json.Unmarshal([]byte(data), &st)
				scenes <- st.Scene
			}
		}
	}()
	next := func() string {
		select {
		case s := <-scenes:
			return s
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for event")
			return ""
		}
	}
	if got := next(); got != "photos" {
		t.Fatalf("initial = %q", got)
	}
	store.SetOverride("menu", "test", 0)
	if got := next(); got != "menu" {
		t.Fatalf("after change = %q", got)
	}
}

func TestPhotos(t *testing.T) {
	srv, _ := setup(t)
	const album = "601a00d7-d875-44be-9c90-e6cc64984400"

	code, st := do(t, "PUT", srv.URL+"/api/widgets/photos",
		`{"settings":{"album":["`+album+`","favorites"],"duration":30,"show_time":true}}`)
	want := "http://kiosk:3000/?album=" + album + "&album=favorites&duration=30&show_time=true"
	if code != 200 || st["photosUrl"] != want {
		t.Fatalf("put = %d %v", code, st["photosUrl"])
	}

	// PATCH changes only what it names; an empty value unsets.
	code, st = do(t, "PATCH", srv.URL+"/api/widgets/photos", `{"settings":{"duration":null,"layout":"portrait"}}`)
	want = "http://kiosk:3000/?album=" + album + "&album=favorites&layout=portrait&show_time=true"
	if code != 200 || st["photosUrl"] != want {
		t.Fatalf("patch = %d %v", code, st["photosUrl"])
	}
	code, got := do(t, "GET", srv.URL+"/api/widgets/photos", "")
	if settings, _ := got["settings"].(map[string]any); code != 200 || got["url"] != want || len(settings) != 3 {
		t.Fatalf("get = %d %v", code, got)
	}

	// A rejected update changes nothing.
	for _, body := range []string{
		`{"settings":{"layout":"diagonal"}}`,
		`{"settings":{"nope":"1"}}`,
		`{"settings":{"person":"favorites"}}`,
		`{}`,
	} {
		if code, _ := do(t, "PUT", srv.URL+"/api/widgets/photos", body); code != 400 {
			t.Errorf("%s = %d, want 400", body, code)
		}
	}
	if _, st = do(t, "GET", srv.URL+"/api/state", ""); st["photosUrl"] != want {
		t.Fatalf("after rejects = %v", st["photosUrl"])
	}

	// PUT replaces everything, so an empty object resets to Kiosk's defaults.
	code, st = do(t, "PUT", srv.URL+"/api/widgets/photos", `{"settings":{}}`)
	if code != 200 || st["photosUrl"] != "http://kiosk:3000/" {
		t.Fatalf("reset = %d %v", code, st["photosUrl"])
	}

	// No Kiosk answers at the test address, so the stock defaults are served.
	code, defaults := do(t, "GET", srv.URL+"/api/widgets/photos/defaults", "")
	if values, _ := defaults["values"].(map[string]any); code != 200 || defaults["fromKiosk"] != false || values["duration"] == nil {
		t.Fatalf("defaults = %d %v", code, defaults)
	}

	code, opts := do(t, "GET", srv.URL+"/api/widgets/photos/options", "")
	if tabs, _ := opts["tabs"].([]any); code != 200 || len(tabs) == 0 {
		t.Fatalf("options = %d %v", code, opts)
	}
}

func TestPhotoLibrary(t *testing.T) {
	const person = "11111111-2222-3333-4444-555555555555"
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/albums":
			w.Write([]byte(`[{"id":"a1","albumName":"Trip","assetCount":3}]`))
		case "/api/people":
			w.Write([]byte(`{"people":[{"id":"` + person + `","name":"Asha"}],"hasNextPage":false}`))
		case "/api/people/" + person + "/thumbnail":
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte("face"))
		case "/api/tags":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"Missing required permission: tag.read"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer fake.Close()
	store, err := state.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(store, Config{
		WebDir:   t.TempDir(),
		Media:    media.New(t.TempDir()),
		KioskURL: "http://kiosk:3000",
		Immich:   &immich.Client{BaseURL: fake.URL, APIKey: "k"},
	}))
	defer srv.Close()

	code, lib := do(t, "GET", srv.URL+"/api/widgets/photos/library", "")
	if code != 200 || lib["configured"] != true {
		t.Fatalf("library = %d %v", code, lib)
	}
	if len(lib["albums"].([]any)) != 1 || len(lib["people"].([]any)) != 1 || len(lib["tags"].([]any)) != 0 {
		t.Fatalf("lists = %v", lib)
	}
	errs := lib["errors"].(map[string]any)
	if msg, _ := errs["tags"].(string); len(errs) != 1 || !strings.Contains(msg, "tag.read") {
		t.Fatalf("errors = %v", errs)
	}

	resp, err := http.Get(srv.URL + "/api/widgets/photos/thumbnail/person/" + person)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("thumbnail = %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	for _, path := range []string{"person/not-an-id", "file/" + person, "asset/" + person} {
		if code, _ := do(t, "GET", srv.URL+"/api/widgets/photos/thumbnail/"+path, ""); code != 404 {
			t.Errorf("%s = %d, want 404", path, code)
		}
	}

	// Without a key the page still loads; it just has nothing to list.
	plain, _ := setup(t)
	if code, lib := do(t, "GET", plain.URL+"/api/widgets/photos/library", ""); code != 200 || lib["configured"] != false {
		t.Fatalf("unconfigured = %d %v", code, lib)
	}
}

func TestNature(t *testing.T) {
	srv, _ := setup(t)
	code, st := do(t, "PUT", srv.URL+"/api/widgets/nature", `{"subject":"forest","seconds":30}`)
	nature, _ := st["nature"].(map[string]any)
	if code != 200 || nature["subject"] != "forest" || nature["seconds"] != 30.0 || nature["clock"] != true {
		t.Fatalf("put = %d %v", code, nature)
	}
	for _, body := range []string{`{"subject":"cities"}`, `{"seconds":1}`, `{"seconds":"soon"}`} {
		if code, _ := do(t, "PUT", srv.URL+"/api/widgets/nature", body); code != 400 {
			t.Errorf("%s = %d, want 400", body, code)
		}
	}
	// Without a key the scenes still exist; there are just no photos.
	if code, body := do(t, "GET", srv.URL+"/api/widgets/nature/photos", ""); code != 503 || body["error"] == nil || st["natureReady"] != false {
		t.Fatalf("no key = %d %v", code, body)
	}

	queries := make(chan string, 1)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries <- r.URL.Query().Get("query") + "/" + r.URL.Query().Get("orientation")
		w.Write([]byte(`[{"id":"a","urls":{"raw":"https://images.unsplash.com/a"},"user":{"name":"Asha"}}]`))
	}))
	defer fake.Close()
	store, err := state.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	keyed := httptest.NewServer(New(store, Config{
		WebDir: t.TempDir(), Media: media.New(t.TempDir()), KioskURL: "http://kiosk:3000",
		Unsplash: &unsplash.Client{AccessKey: "k", BaseURL: fake.URL},
	}))
	defer keyed.Close()
	code, body := do(t, "GET", keyed.URL+"/api/widgets/nature/photos?orientation=landscape", "")
	if photos, _ := body["photos"].([]any); code != 200 || len(photos) != 1 {
		t.Fatalf("photos = %d %v", code, body)
	}
	if got := <-queries; got != "nature landscape/landscape" {
		t.Fatalf("query = %q", got)
	}
}
