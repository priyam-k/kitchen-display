// Package unsplash supplies the photos of the nature scene. It fetches them
// in batches and keeps each batch for a while, because a free Unsplash key
// allows only 50 requests an hour. Only the list comes through here: Unsplash
// requires the images themselves to be loaded from its own addresses.
package unsplash

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// utm is the referral tag Unsplash asks for on links back to it.
const utm = "utm_source=kitchen_display&utm_medium=referral"

const (
	batchSize = 30 // the most Unsplash returns at once
	// A batch is reused for this long however often it is asked for, which
	// caps the requests for one subject and orientation at 10 an hour.
	batchAge = 6 * time.Minute
	// After a failure, wait this long before asking again.
	retryAfter = time.Minute
)

// Photo is one photo to show, with the credit that has to go with it.
type Photo struct {
	ID string `json:"id"`
	// URL is the full image on Unsplash's servers. Size and crop are chosen
	// by adding w, h and fit parameters to it; the ones it has must stay.
	URL          string `json:"url"`
	Color        string `json:"color"` // average colour, to show while loading
	Photographer string `json:"photographer"`
	Profile      string `json:"profile"`
}

// Error is a non-2xx answer from Unsplash.
type Error struct{ Status int }

func (e *Error) Error() string { return fmt.Sprintf("unsplash: HTTP %d", e.Status) }

// Client is safe for concurrent use.
type Client struct {
	AccessKey string
	BaseURL   string       // empty uses https://api.unsplash.com
	HTTP      *http.Client // nil uses a client with a 15s timeout

	mu      sync.Mutex
	batches map[string]*batch
}

type batch struct {
	mu      sync.Mutex // held while fetching, so callers share one request
	photos  []Photo
	fetched time.Time
	failed  time.Time
	err     error
}

var defaultHTTP = &http.Client{Timeout: 15 * time.Second}

// Photos returns a batch of random photos matching query. orientation is
// "portrait" or "landscape". If Unsplash can't be reached, the previous batch
// is returned as long as there is one.
func (c *Client) Photos(ctx context.Context, query, orientation string) ([]Photo, error) {
	key := orientation + "|" + query
	c.mu.Lock()
	if c.batches == nil {
		c.batches = map[string]*batch{}
	}
	b := c.batches[key]
	if b == nil {
		b = &batch{}
		c.batches[key] = b
	}
	c.mu.Unlock()

	b.mu.Lock()
	defer b.mu.Unlock()
	fresh := len(b.photos) > 0 && time.Since(b.fetched) < batchAge
	resting := b.err != nil && time.Since(b.failed) < retryAfter
	if !fresh && !resting {
		photos, err := c.fetch(ctx, query, orientation)
		switch {
		case err == nil:
			b.photos, b.fetched, b.err = photos, time.Now(), nil
		case ctx.Err() != nil:
			// The caller went away; that says nothing about Unsplash.
			return nil, err
		default:
			b.err, b.failed = err, time.Now()
		}
	}
	if len(b.photos) > 0 {
		return b.photos, nil
	}
	return nil, b.err
}

func (c *Client) fetch(ctx context.Context, query, orientation string) ([]Photo, error) {
	base := c.BaseURL
	if base == "" {
		base = "https://api.unsplash.com"
	}
	params := url.Values{
		"query":          {query},
		"orientation":    {orientation},
		"content_filter": {"high"},
		"count":          {strconv.Itoa(batchSize)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/photos/random?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Client-ID "+c.AccessKey)
	req.Header.Set("Accept-Version", "v1")
	client := c.HTTP
	if client == nil {
		client = defaultHTTP
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &Error{Status: resp.StatusCode}
	}
	var raw []struct {
		ID    string `json:"id"`
		Color string `json:"color"`
		URLs  struct {
			Raw string `json:"raw"`
		} `json:"urls"`
		User struct {
			Name  string `json:"name"`
			Links struct {
				HTML string `json:"html"`
			} `json:"links"`
		} `json:"user"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("unsplash: %w", err)
	}
	photos := make([]Photo, 0, len(raw))
	seen := map[string]bool{}
	for _, p := range raw {
		if seen[p.ID] || !strings.HasPrefix(p.URLs.Raw, "https://") {
			continue
		}
		seen[p.ID] = true
		profile := ""
		if strings.HasPrefix(p.User.Links.HTML, "https://") {
			profile = p.User.Links.HTML + "?" + utm
		}
		photos = append(photos, Photo{
			ID: p.ID, URL: p.URLs.Raw, Color: p.Color, Photographer: p.User.Name, Profile: profile,
		})
	}
	if len(photos) == 0 {
		return nil, fmt.Errorf("unsplash: no photos for %q", query)
	}
	return photos, nil
}
