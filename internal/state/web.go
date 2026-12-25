package state

import (
	"net/url"
	"strings"
)

const maxWebURL = 2048

// Web is the settings of the website scene.
type Web struct {
	URL string `json:"url"` // empty until one is set
	// Rev goes up every time the address is set, even to the same one, which
	// tells the display to load it afresh.
	Rev int `json:"rev"`
}

// ParseWebURL checks an address as someone might type it. "https://" is
// assumed if it's missing. Empty stays empty.
func ParseWebURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || len(raw) > maxWebURL {
		return "", ErrInvalidWebURL
	}
	return u.String(), nil
}

// SetWeb sets the website to show. An empty address clears it.
func (s *Store) SetWeb(address string) error {
	clean, err := ParseWebURL(address)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.p.Web = Web{URL: clean, Rev: s.p.Web.Rev + 1}
	return s.commitLocked()
}
