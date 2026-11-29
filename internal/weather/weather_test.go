package weather

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sample = `{
  "current": {"temperature_2m": 61.4, "apparent_temperature": 58.9, "weather_code": 0, "is_day": 0},
  "daily": {
    "time": ["2026-11-29", "2026-11-30"],
    "weather_code": [63, 2],
    "temperature_2m_max": [64.1, 70.0],
    "temperature_2m_min": [50.2, 52.3],
    "precipitation_probability_max": [79.6, null]
  }
}`

func TestFetch(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Write([]byte(sample))
	}))
	defer srv.Close()

	c := &Client{Lat: 1.5, Lon: -2.25, Imperial: true, BaseURL: srv.URL}
	r, err := c.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Units != "°F" {
		t.Errorf("units = %q", r.Units)
	}
	if r.Current.Icon != "clear-night" || r.Current.Label != "Clear" {
		t.Errorf("current = %+v", r.Current)
	}
	if len(r.Days) != 2 {
		t.Fatalf("days = %d", len(r.Days))
	}
	if d := r.Days[0]; d.Icon != "rain" || d.Precip == nil || *d.Precip != 80 {
		t.Errorf("day 0 = %+v", d)
	}
	if d := r.Days[1]; d.Icon != "partly" || d.Precip != nil {
		t.Errorf("day 1 = %+v", d)
	}
	for _, want := range []string{"latitude=1.5000", "longitude=-2.2500", "temperature_unit=fahrenheit"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q missing %q", gotQuery, want)
		}
	}
}

func TestFetchHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	defer srv.Close()
	if _, err := (&Client{BaseURL: srv.URL}).Fetch(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}
