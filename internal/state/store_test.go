package state

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"kitchen-display/internal/kiosk"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDefaultsAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "state.json")
	s := open(t, path)
	if snap := s.Snapshot(); snap.Scene != DefaultScene || snap.Override != nil {
		t.Fatalf("defaults = %+v", snap)
	}
	if err := s.SetBase("board"); err != nil {
		t.Fatal(err)
	}
	title, text, theme := "Dinner", "# Mains\nDal - with rice", "noir"
	images := []string{"https://example.com/dal.jpg"}
	if err := s.UpdateMenu(MenuPatch{Title: &title, Text: &text, Theme: &theme, Images: &images}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOverride("menu", "test", 0); err != nil {
		t.Fatal(err)
	}

	snap := open(t, path).Snapshot()
	if snap.Base != "board" || snap.Scene != "menu" || snap.Menu.Title != "Dinner" {
		t.Fatalf("reloaded = %+v", snap)
	}
	if len(snap.Menu.Sections) != 1 || snap.Menu.Sections[0].Items[0].Note != "with rice" {
		t.Fatalf("menu = %+v", snap.Menu)
	}
	if snap.Menu.Theme != "noir" || !reflect.DeepEqual(snap.Menu.Images, images) {
		t.Fatalf("menu style = %q %v", snap.Menu.Theme, snap.Menu.Images)
	}
}

func TestUpdateMenuIsPartialAndValidated(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "state.json"))
	if m := s.Snapshot().Menu; m.Theme != DefaultTheme || m.Images == nil || len(m.Images) != 0 {
		t.Fatalf("defaults = %+v", m)
	}
	title, theme := "Brunch", "bistro"
	s.UpdateMenu(MenuPatch{Title: &title})
	s.UpdateMenu(MenuPatch{Theme: &theme})
	if m := s.Snapshot().Menu; m.Title != "Brunch" || m.Theme != "bistro" {
		t.Fatalf("after partial updates = %+v", m)
	}

	bad := "neon"
	if err := s.UpdateMenu(MenuPatch{Theme: &bad}); err != ErrUnknownTheme {
		t.Errorf("theme err = %v", err)
	}
	many := make([]string, MaxMenuImages+1)
	if err := s.UpdateMenu(MenuPatch{Images: &many}); err != ErrTooManyImages {
		t.Errorf("images err = %v", err)
	}
	if m := s.Snapshot().Menu; m.Theme != "bistro" || len(m.Images) != 0 {
		t.Fatalf("rejected updates changed the menu: %+v", m)
	}
}

func TestUnknownScene(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "state.json"))
	if err := s.SetBase("nope"); err != ErrUnknownScene {
		t.Errorf("SetBase err = %v", err)
	}
	if err := s.SetOverride("nope", "", 0); err != ErrUnknownScene {
		t.Errorf("SetOverride err = %v", err)
	}
}

func TestOverrideExpiresAndNotifies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := open(t, path)
	ch, cancel := s.Subscribe()
	defer cancel()

	if err := s.SetOverride("menu", "test", 40*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	<-ch
	if got := s.Snapshot().Scene; got != "menu" {
		t.Fatalf("scene = %q", got)
	}
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("no notification on expiry")
	}
	if snap := s.Snapshot(); snap.Scene != DefaultScene || snap.Override != nil {
		t.Fatalf("after expiry = %+v", snap)
	}
	if snap := open(t, path).Snapshot(); snap.Override != nil {
		t.Fatalf("expiry not persisted: %+v", snap)
	}
}

func TestReplacedOverrideOutlivesOldTimer(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "state.json"))
	s.SetOverride("menu", "", 30*time.Millisecond)
	s.SetOverride("board", "", 0)
	time.Sleep(120 * time.Millisecond)
	if got := s.Snapshot().Scene; got != "board" {
		t.Fatalf("scene = %q", got)
	}
}

func TestExpiredOverrideDroppedOnOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := open(t, path)
	s.SetOverride("menu", "", time.Hour)
	// Rewind the expiry and save, as if the server had been down past it.
	s.mu.Lock()
	past := time.Now().Add(-time.Minute)
	s.p.Override.ExpiresAt = &past
	s.commitLocked()
	s.mu.Unlock()

	if snap := open(t, path).Snapshot(); snap.Override != nil || snap.Scene != DefaultScene {
		t.Fatalf("snapshot = %+v", snap)
	}
}

func TestParseMenu(t *testing.T) {
	got := ParseMenu("Chai\n\n# Mains \nDal - with rice - extra\n  Paneer tikka\n## Sides\n")
	want := []MenuSection{
		{Heading: "", Items: []MenuItem{{Name: "Chai"}}},
		{Heading: "Mains", Items: []MenuItem{{Name: "Dal", Note: "with rice - extra"}, {Name: "Paneer tikka"}}},
		{Heading: "Sides", Items: []MenuItem{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if got := ParseMenu(""); got == nil || len(got) != 0 {
		t.Fatalf("empty = %#v", got)
	}
}

func TestPhotosPersistAndValidate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := open(t, path)
	if got := s.Snapshot().Photos; got == nil || len(got) != 0 {
		t.Fatalf("default photos = %#v", got)
	}
	if err := s.SetPhotos(kiosk.Settings{"duration": {" 30 "}, "theme": {""}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPhotos(kiosk.Settings{"duration": {"soon"}}); !errors.Is(err, kiosk.ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
	want := kiosk.Settings{"duration": {"30"}}
	if got := s.Snapshot().Photos; !reflect.DeepEqual(got, want) {
		t.Fatalf("photos = %v", got)
	}
	if got := open(t, path).Snapshot().Photos; !reflect.DeepEqual(got, want) {
		t.Fatalf("reopened photos = %v", got)
	}
}
