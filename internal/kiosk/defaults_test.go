package kiosk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// A trimmed copy of what Kiosk 0.48 serves at /config.
const sampleConfig = `immich_api_key: REDACTED
show_time: true
time_format: "12"
date_format: MM/DD/YYYY
duration: 45
people: []
albums:
    - 601a00d7-d875-44be-9c90-e6cc64984400
    - favorites
excluded_albums: []
image_time_format: ""
layout: splitview
image_location:
    hide_city: true
    hide_state: false
more_info:
    display: true
    like_button_action:
        - favorite
        - album
    show:
        asset_link: false
weather:
    locations:
        - name: home
          default: true
    rotation_interval: 60
kiosk:
    port: 3000
    debug: false
immich_version: 3.4.2
`

func TestParseConfig(t *testing.T) {
	want := Settings{
		"show_time":                    {"true"},
		"time_format":                  {"12"},
		"date_format":                  {"MM/DD/YYYY"},
		"duration":                     {"45"},
		"album":                        {"601a00d7-d875-44be-9c90-e6cc64984400", "favorites"},
		"layout":                       {"splitview"},
		"image_location_hide_city":     {"true"},
		"image_location_hide_state":    {"false"},
		"more_info_display":            {"true"},
		"more_info_like_button_action": {"favorite", "album"},
		"more_info_show_asset_link":    {"false"},
	}
	if got := ParseConfig([]byte(sampleConfig)); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if got := ParseConfig([]byte("<html>not yaml</html>")); len(got) != 0 {
		t.Fatalf("junk parsed as %v", got)
	}
}

func TestStockDefaultsAreValid(t *testing.T) {
	clean, err := Normalize(StockDefaults())
	if err != nil || len(clean) != len(stock) {
		t.Fatalf("stock defaults: %d of %d valid, %v", len(clean), len(stock), err)
	}
}

func TestFetchDefaults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/config" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(sampleConfig))
	}))
	defer srv.Close()

	// The address may carry settings of its own; they don't affect the lookup.
	got, err := FetchDefaults(context.Background(), srv.Client(), srv.URL+"/?password=x")
	if err != nil {
		t.Fatal(err)
	}
	// Kiosk's config wins; anything it doesn't mention keeps the stock value.
	if got["layout"][0] != "splitview" || got["duration"][0] != "45" || got["transition"][0] != "none" {
		t.Fatalf("defaults = %v", got)
	}
	if _, err := FetchDefaults(context.Background(), srv.Client(), srv.URL+"/missing"); err == nil {
		t.Fatal("expected an error when /config is unavailable")
	}
}
