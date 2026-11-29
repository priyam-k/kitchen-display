package kiosk

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

const id1, id2 = "601a00d7-d875-44be-9c90-e6cc64984400", "b3ad9dcf-6b94-4070-889c-d8d5fbebb379"

func TestParamsAreUnique(t *testing.T) {
	n := 0
	for _, tab := range Tabs {
		for _, section := range tab.Sections {
			n += len(section.Fields)
		}
	}
	if n != len(fields) {
		t.Fatalf("%d fields but %d distinct params", n, len(fields))
	}
}

func TestDecodeAndNormalize(t *testing.T) {
	var s Settings
	body := `{"duration": 30, "show_time": true, "album": ["` + id1 + `", "favorites", " ` + id1 + ` "],
		"layout": "portrait", "theme": null, "date_format": "  ", "more_info_like_button_action": ["album"]}`
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	got, err := Normalize(s)
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{
		"duration":                     {"30"},
		"show_time":                    {"true"},
		"album":                        {id1, "favorites"},
		"layout":                       {"portrait"},
		"more_info_like_button_action": {"album"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestNormalizeRejects(t *testing.T) {
	bad := []Settings{
		{"nope": {"1"}},
		{"show_time": {"yes"}},
		{"layout": {"diagonal"}},
		{"layout": {"single", "portrait"}},
		{"duration": {"1.5"}},
		{"duration": {"-1"}},
		{"rating": {"6"}},
		{"person": {"favorites"}},
		{"exclude_album": {"all"}},
		{"album": {"not-an-id"}},
		{"date_format": {"a\nb"}},
	}
	for _, s := range bad {
		out, err := Normalize(s)
		if !errors.Is(err, ErrInvalid) || len(out) != 0 {
			t.Errorf("%v: out=%v err=%v", s, out, err)
		}
	}
	// Valid parameters survive next to an invalid one.
	out, err := Normalize(Settings{"duration": {"10"}, "nope": {"1"}})
	if err == nil || !reflect.DeepEqual(out, Settings{"duration": {"10"}}) {
		t.Fatalf("out=%v err=%v", out, err)
	}
}

func TestBuildURL(t *testing.T) {
	s := Settings{"person": {id1, id2}, "duration": {"30"}, "date_format": {"DD/MM/YYYY"}}
	got, err := BuildURL("http://kiosk:3000", s)
	want := "http://kiosk:3000/?date_format=DD%2FMM%2FYYYY&duration=30&person=" + id1 + "&person=" + id2
	if err != nil || got != want {
		t.Fatalf("got %q, %v", got, err)
	}
	got, _ = BuildURL("http://kiosk:3000/?password=x&duration=5", Settings{"duration": {"30"}})
	if got != "http://kiosk:3000/?duration=30&password=x" {
		t.Fatalf("got %q", got)
	}
	if got, _ = BuildURL("http://kiosk:3000", nil); got != "http://kiosk:3000/" {
		t.Fatalf("got %q", got)
	}
	if _, err := BuildURL("kiosk:3000", nil); err == nil {
		t.Fatal("expected an error for an address without a scheme")
	}
}
