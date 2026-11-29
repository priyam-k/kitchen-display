package immich

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func fake(t *testing.T) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/albums", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"id":"a1","albumName":"Trip","assetCount":12,"albumThumbnailAssetId":"c1"},
			{"id":"a2","albumName":"Empty","assetCount":0,"albumThumbnailAssetId":null}]`)
	})
	mux.HandleFunc("GET /api/people", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			fmt.Fprint(w, `{"people":[{"id":"p1","name":"Asha"},{"id":"p2","name":""}],"hasNextPage":true}`)
			return
		}
		fmt.Fprint(w, `{"people":[{"id":"p3","name":"Ravi"}],"hasNextPage":false}`)
	})
	mux.HandleFunc("GET /api/tags", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"id":"t1","name":"Italy","value":"Trips/Italy"}]`)
	})
	mux.HandleFunc("GET /api/people/p1/thumbnail", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		fmt.Fprint(w, "face")
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"message":"Invalid API key","statusCode":401}`)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL + "/", APIKey: "secret"}
}

func TestLists(t *testing.T) {
	c, ctx := fake(t), context.Background()

	albums, err := c.Albums(ctx)
	want := []Album{{ID: "a1", Name: "Trip", Count: 12, Cover: "c1"}, {ID: "a2", Name: "Empty"}}
	if err != nil || !reflect.DeepEqual(albums, want) {
		t.Fatalf("albums = %v, %v", albums, err)
	}
	// Both pages are read, and the unnamed person is dropped.
	people, err := c.People(ctx)
	if err != nil || !reflect.DeepEqual(people, []Person{{"p1", "Asha"}, {"p3", "Ravi"}}) {
		t.Fatalf("people = %v, %v", people, err)
	}
	tags, err := c.Tags(ctx)
	if err != nil || !reflect.DeepEqual(tags, []Tag{{"t1", "Trips/Italy"}}) {
		t.Fatalf("tags = %v, %v", tags, err)
	}
}

func TestThumbnailAndErrors(t *testing.T) {
	c, ctx := fake(t), context.Background()

	resp, err := c.PersonThumbnail(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "face" || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("thumbnail = %q", body)
	}

	c.APIKey = "wrong"
	_, err = c.Albums(ctx)
	var ie *Error
	if !errors.As(err, &ie) || ie.Status != 401 || ie.Message != "Invalid API key" {
		t.Fatalf("err = %v", err)
	}
}
