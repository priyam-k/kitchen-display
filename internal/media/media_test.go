package media

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func pngDataURI(t *testing.T, size int) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, size, size))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestSaveServeAndPrune(t *testing.T) {
	s := New(t.TempDir())
	a, err := s.SaveDataURI(pngDataURI(t, 2))
	if err != nil {
		t.Fatal(err)
	}
	again, _ := s.SaveDataURI(pngDataURI(t, 2))
	b, _ := s.SaveDataURI(pngDataURI(t, 3))
	if !strings.HasPrefix(a, URLPrefix) || !strings.HasSuffix(a, ".png") || a != again || a == b {
		t.Fatalf("paths: %q %q %q", a, again, b)
	}
	if !s.Has(a) || s.Has("/media/../state.json") || s.Has("/media/nope.png") {
		t.Fatal("Has is wrong")
	}

	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + a)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("serve = %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if resp, _ := http.Get(srv.URL + "/media/"); resp.StatusCode != 404 {
		t.Fatalf("directory listing = %d", resp.StatusCode)
	}

	s.Prune([]string{b})
	if s.Has(a) || !s.Has(b) {
		t.Fatal("Prune kept the wrong files")
	}
}

func TestSaveRejects(t *testing.T) {
	s := New(t.TempDir())
	text := base64.StdEncoding.EncodeToString([]byte("<svg onload=alert(1)>"))
	for name, uri := range map[string]string{
		"not a data uri": "https://example.com/a.png",
		"not base64":     "data:image/png,rawbytes",
		"bad base64":     "data:image/png;base64,@@@@",
		"not an image":   "data:image/png;base64," + text,
	} {
		if _, err := s.SaveDataURI(uri); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
