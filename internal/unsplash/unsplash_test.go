package unsplash

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPhotos(t *testing.T) {
	requests, status := 0, http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		q := r.URL.Query()
		if r.URL.Path != "/photos/random" || q.Get("orientation") != "portrait" || q.Get("count") != "30" ||
			r.Header.Get("Authorization") != "Client-ID key" {
			t.Errorf("request = %s %v", r.URL, r.Header)
		}
		w.WriteHeader(status)
		// A repeat, and one without a usable address, are both dropped.
		fmt.Fprint(w, `[
			{"id":"a","color":"#123456","urls":{"raw":"https://images.unsplash.com/a?ixid=1"},
			 "user":{"name":"Asha","links":{"html":"https://unsplash.com/@asha"}}},
			{"id":"a","urls":{"raw":"https://images.unsplash.com/a?ixid=1"}},
			{"id":"b","urls":{"raw":""}}]`)
	}))
	defer srv.Close()
	c := &Client{AccessKey: "key", BaseURL: srv.URL}
	ctx := context.Background()

	photos, err := c.Photos(ctx, "forest", "portrait")
	want := Photo{ID: "a", URL: "https://images.unsplash.com/a?ixid=1", Color: "#123456", Photographer: "Asha",
		Profile: "https://unsplash.com/@asha?" + utm}
	if err != nil || len(photos) != 1 || photos[0] != want {
		t.Fatalf("photos = %+v, %v", photos, err)
	}
	// Asking again reuses the batch.
	c.Photos(ctx, "forest", "portrait")
	if requests != 1 {
		t.Fatalf("%d requests, want 1", requests)
	}

	// An old batch is replaced, or kept if Unsplash fails.
	status = http.StatusForbidden
	c.batches["portrait|forest"].fetched = time.Now().Add(-time.Hour)
	if photos, err = c.Photos(ctx, "forest", "portrait"); err != nil || len(photos) != 1 || requests != 2 {
		t.Fatalf("stale = %v, %v after %d requests", photos, err, requests)
	}

	// With nothing to fall back on the error comes through, without asking
	// Unsplash again each time.
	for i := 0; i < 3; i++ {
		_, err = c.Photos(ctx, "ocean", "portrait")
		var ue *Error
		if !errors.As(err, &ue) || ue.Status != http.StatusForbidden {
			t.Fatalf("err = %v", err)
		}
	}
	if requests != 3 {
		t.Fatalf("%d requests, want 3", requests)
	}
}
