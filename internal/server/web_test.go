package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWeb(t *testing.T) {
	srv, _ := setup(t)
	put := func(url string) (int, map[string]any) {
		return do(t, "PUT", srv.URL+"/api/widgets/web", `{"url":"`+url+`"}`)
	}

	code, st := put(" example.com/watch?v=1 ")
	web, _ := st["web"].(map[string]any)
	if code != 200 || web["url"] != "https://example.com/watch?v=1" || web["rev"] != 1.0 {
		t.Fatalf("put = %d %v", code, web)
	}
	// Setting the same address again still asks for a reload.
	if _, st = put("https://example.com/watch?v=1"); st["web"].(map[string]any)["rev"] != 2.0 {
		t.Fatalf("again = %v", st["web"])
	}
	for _, bad := range []string{"javascript://alert(1)", "file:///etc/passwd", "https://", srv.URL + "/control"} {
		if code, _ := put(bad); code != 400 {
			t.Errorf("%s = %d, want 400", bad, code)
		}
	}
	if code, _ := do(t, "PUT", srv.URL+"/api/widgets/web", `{}`); code != 400 {
		t.Errorf("no url = %d, want 400", code)
	}

	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/closed":
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		case "/blocked":
			w.WriteHeader(403)
		}
	}))
	defer site.Close()
	for path, want := range map[string]string{"/open": "", "/closed": "doesn't allow", "/blocked": "HTTP 403"} {
		put(site.URL + path)
		code, res := do(t, "GET", srv.URL+"/api/widgets/web/check", "")
		problem, _ := res["problem"].(string)
		if code != 200 || (want == "") != (problem == "") || !strings.Contains(problem, want) {
			t.Errorf("%s = %d %q", path, code, problem)
		}
	}
}

func TestFramingForbidden(t *testing.T) {
	for _, c := range []struct {
		csp, xfo string
		want     bool
	}{
		{"", "", false},
		{"", "deny", true},
		{"default-src 'self'", "", false},
		{"default-src 'self'; frame-ancestors 'none'", "", true},
		{"frame-ancestors 'self' https://partner.example", "", true},
		{"frame-ancestors *", "DENY", false},
	} {
		h := http.Header{}
		if c.csp != "" {
			h.Set("Content-Security-Policy", c.csp)
		}
		if c.xfo != "" {
			h.Set("X-Frame-Options", c.xfo)
		}
		if got := framingForbidden(h); got != c.want {
			t.Errorf("%+v = %v", c, got)
		}
	}
}
