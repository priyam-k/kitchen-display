package server

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kitchen-display/internal/state"
)

func setup(t *testing.T) (*httptest.Server, *state.Store) {
	t.Helper()
	store, err := state.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(store, Config{WebDir: t.TempDir(), ImmichFrameURL: "http://frame", Build: "b1"}))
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
	if code != 200 || st["scene"] != "photos" || st["build"] != "b1" || st["immichFrameUrl"] != "http://frame" {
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
	if menu["title"] != "Dinner" || len(menu["sections"].([]any)) != 1 {
		t.Fatalf("menu = %v", menu)
	}
	if code, m := do(t, "GET", srv.URL+"/api/widgets/menu", ""); code != 200 || m["title"] != "Dinner" {
		t.Fatalf("get = %d %v", code, m)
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
