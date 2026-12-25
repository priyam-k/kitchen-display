package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"kitchen-display/internal/state"
)

func (s *server) getWeb(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Web)
}

// putWeb sets the website of the website scene, and reloads it if it is
// already on screen.
func (s *server) putWeb(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL *string `json:"url"`
	}
	if !readJSON(w, r, &req, maxBody) {
		return
	}
	if req.URL == nil {
		writeError(w, http.StatusBadRequest, `"url" is required`)
		return
	}
	// The sandbox lets a site keep its own origin, so that its cookies and
	// storage work. A page from this server would then share the display's
	// origin and could undo the sandbox.
	if clean, err := state.ParseWebURL(*req.URL); err == nil && clean != "" {
		if u, err := url.Parse(clean); err == nil && strings.EqualFold(u.Host, r.Host) {
			writeError(w, http.StatusBadRequest, "The display can't show its own pages as a website.")
			return
		}
	}
	s.finish(w, s.store.SetWeb(*req.URL))
}

// checkWeb reports whether the current website can be expected to work in a
// frame. Many sites forbid it, and the browser then shows only a blank or
// error page, with no way for the display to notice.
func (s *server) checkWeb(w http.ResponseWriter, r *http.Request) {
	address := s.store.Snapshot().Web.URL
	problem := ""
	if address != "" {
		problem = framingProblem(r.Context(), address)
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": address, "problem": problem})
}

func framingProblem(ctx context.Context, address string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "That address isn't valid."
	}
	// Some sites answer anything that doesn't look like a browser differently.
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,*/*")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("website check: %v", err)
		return "The server couldn't open this site. Check the address."
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		// Often bot protection, whose headers say nothing about the site.
		return fmt.Sprintf("The site answered the server with an error (HTTP %d), so it may not load on the display.", resp.StatusCode)
	}
	if framingForbidden(resp.Header) {
		return "This site doesn't allow being shown inside another page, so the display will show a blank or error page."
	}
	return ""
}

// framingForbidden reads the two headers a site can forbid framing with. The
// display is a plain http page on another origin, so only a rule that lets
// everyone in, or all http pages, lets it in.
func framingForbidden(h http.Header) bool {
	ruled := false
	for _, policy := range h.Values("Content-Security-Policy") {
		for _, directive := range strings.FieldsFunc(policy, func(r rune) bool { return r == ';' || r == ',' }) {
			words := strings.Fields(strings.ToLower(directive))
			if len(words) == 0 || words[0] != "frame-ancestors" {
				continue
			}
			ruled = true
			open := false
			for _, source := range words[1:] {
				open = open || source == "*" || source == "http:" || source == "http://*"
			}
			if !open {
				return true
			}
		}
	}
	if ruled {
		return false // frame-ancestors overrides X-Frame-Options
	}
	switch strings.ToUpper(strings.TrimSpace(h.Get("X-Frame-Options"))) {
	case "DENY", "SAMEORIGIN":
		return true
	}
	return false
}
