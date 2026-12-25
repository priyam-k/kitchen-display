// Package state owns everything the display shows: the active scene, the
// menu, the photo settings, and the latest weather. It persists the durable parts to a JSON file
// and notifies subscribers on every change.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"kitchen-display/internal/kiosk"
	"kitchen-display/internal/weather"
)

var (
	ErrUnknownScene   = errors.New("unknown scene")
	ErrUnknownTheme   = errors.New("unknown menu theme")
	ErrInvalidWebURL  = errors.New("not a web address")
	ErrUnknownSubject = errors.New("unknown nature subject")
	ErrNatureSeconds  = fmt.Errorf("seconds must be between %d and %d", MinNatureSeconds, MaxNatureSeconds)
	ErrTooManyImages  = fmt.Errorf("at most %d menu images", MaxMenuImages)
)

// Override temporarily replaces the base scene. A nil ExpiresAt means it
// stays until cleared.
type Override struct {
	Scene     string     `json:"scene"`
	Source    string     `json:"source,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

// Snapshot is a consistent copy of the state, safe to serialize.
type Snapshot struct {
	Scene    string          `json:"scene"` // what the display should show now
	Base     string          `json:"base"`
	Override *Override       `json:"override"`
	Menu     Menu            `json:"menu"`
	Photos   kiosk.Settings  `json:"photos"` // Immich Kiosk settings; never nil
	Nature   Nature          `json:"nature"`
	Web      Web             `json:"web"`
	Weather  *weather.Report `json:"weather"`
}

// persisted is the on-disk shape. Weather is deliberately not saved.
type persisted struct {
	Base       string         `json:"base"`
	Override   *Override      `json:"override,omitempty"`
	MenuTitle  string         `json:"menuTitle"`
	MenuText   string         `json:"menuText"`
	MenuTheme  string         `json:"menuTheme"`
	MenuImages []string       `json:"menuImages"`
	Photos     kiosk.Settings `json:"photos,omitempty"`
	Nature     Nature         `json:"nature"`
	Web        Web            `json:"web"`
}

type Store struct {
	mu      sync.Mutex
	path    string
	p       persisted
	weather *weather.Report
	timer   *time.Timer
	subs    map[chan struct{}]struct{}
}

// Open loads the state file at path, creating defaults if it doesn't exist.
func Open(path string) (*Store, error) {
	s := &Store{
		path: path,
		p:    persisted{Base: DefaultScene, MenuTitle: "Menu", MenuTheme: DefaultTheme, Nature: defaultNature},
		subs: map[chan struct{}]struct{}{},
	}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		// first run
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(data, &s.p); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	if !ValidScene(s.p.Base) {
		s.p.Base = DefaultScene
	}
	if !ValidTheme(s.p.MenuTheme) {
		s.p.MenuTheme = DefaultTheme
	}
	if len(s.p.MenuImages) > MaxMenuImages {
		s.p.MenuImages = s.p.MenuImages[:MaxMenuImages]
	}
	// Settings saved by an older version may no longer be valid; keep the rest.
	s.p.Photos, _ = kiosk.Normalize(s.p.Photos)
	if _, ok := FindSubject(s.p.Nature.Subject); !ok {
		s.p.Nature.Subject = DefaultSubject
	}
	if !validNatureSeconds(s.p.Nature.Seconds) {
		s.p.Nature.Seconds = defaultNature.Seconds
	}
	if o := s.p.Override; o != nil {
		expired := o.ExpiresAt != nil && !o.ExpiresAt.After(time.Now())
		if expired || !ValidScene(o.Scene) {
			s.p.Override = nil
		}
	}
	s.mu.Lock()
	s.scheduleExpiryLocked()
	s.mu.Unlock()
	return s, nil
}

func (s *Store) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := Snapshot{
		Scene: s.p.Base,
		Base:  s.p.Base,
		Menu: Menu{
			Title:    s.p.MenuTitle,
			Text:     s.p.MenuText,
			Theme:    s.p.MenuTheme,
			Images:   append([]string{}, s.p.MenuImages...),
			Sections: ParseMenu(s.p.MenuText),
		},
		Photos:  copySettings(s.p.Photos),
		Nature:  s.p.Nature,
		Web:     s.p.Web,
		Weather: s.weather,
	}
	if o := s.p.Override; o != nil {
		c := *o
		snap.Override = &c
		snap.Scene = c.Scene
	}
	return snap
}

func (s *Store) SetBase(scene string) error {
	if !ValidScene(scene) {
		return ErrUnknownScene
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.p.Base = scene
	return s.commitLocked()
}

// SetOverride shows scene instead of the base scene. ttl <= 0 means until
// cleared; otherwise the display falls back to the base scene after ttl.
func (s *Store) SetOverride(scene, source string, ttl time.Duration) error {
	if !ValidScene(scene) {
		return ErrUnknownScene
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o := &Override{Scene: scene, Source: source}
	if ttl > 0 {
		t := time.Now().Add(ttl).UTC()
		o.ExpiresAt = &t
	}
	s.p.Override = o
	s.scheduleExpiryLocked()
	return s.commitLocked()
}

func (s *Store) ClearOverride() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.p.Override == nil {
		return nil
	}
	s.p.Override = nil
	s.scheduleExpiryLocked()
	return s.commitLocked()
}

// UpdateMenu applies the non-nil fields of patch. Image entries are taken as
// given; the caller is responsible for them being displayable URLs.
func (s *Store) UpdateMenu(patch MenuPatch) error {
	if patch.Theme != nil && !ValidTheme(*patch.Theme) {
		return ErrUnknownTheme
	}
	if patch.Images != nil && len(*patch.Images) > MaxMenuImages {
		return ErrTooManyImages
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if patch.Title != nil {
		s.p.MenuTitle = *patch.Title
	}
	if patch.Text != nil {
		s.p.MenuText = *patch.Text
	}
	if patch.Theme != nil {
		s.p.MenuTheme = *patch.Theme
	}
	if patch.Images != nil {
		s.p.MenuImages = append([]string{}, *patch.Images...)
	}
	return s.commitLocked()
}

// SetPhotos replaces the photo settings. Nothing changes if any of them is
// invalid; the error then wraps kiosk.ErrInvalid.
func (s *Store) SetPhotos(settings kiosk.Settings) error {
	clean, err := kiosk.Normalize(settings)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.p.Photos = clean
	return s.commitLocked()
}

func copySettings(in kiosk.Settings) kiosk.Settings {
	out := make(kiosk.Settings, len(in))
	for param, values := range in {
		out[param] = append([]string{}, values...)
	}
	return out
}

// SetWeather replaces the weather report. The report must not be mutated
// afterwards.
func (s *Store) SetWeather(r *weather.Report) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.weather = r
	s.notifyLocked()
}

// Subscribe returns a channel that receives a signal after each change, and
// a function to unsubscribe. Signals are coalesced: read Snapshot on each.
func (s *Store) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}
}

func (s *Store) scheduleExpiryLocked() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	o := s.p.Override
	if o == nil || o.ExpiresAt == nil {
		return
	}
	s.timer = time.AfterFunc(time.Until(*o.ExpiresAt), s.expire)
}

func (s *Store) expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.p.Override
	// A newer override may have replaced the one this timer was set for.
	if o == nil || o.ExpiresAt == nil || o.ExpiresAt.After(time.Now()) {
		return
	}
	s.p.Override = nil
	s.timer = nil
	_ = s.commitLocked() // the in-memory change stands even if the save fails
}

// commitLocked notifies subscribers and saves. The in-memory change always
// takes effect; a returned error means only that it wasn't persisted.
func (s *Store) commitLocked() error {
	s.notifyLocked()
	data, err := json.MarshalIndent(s.p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) notifyLocked() {
	for ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
