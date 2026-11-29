// Package immich reads the lists the control page offers when choosing what
// photos to show: albums, people and tags, plus their thumbnails. It only
// ever reads from Immich.
package immich

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client talks to an Immich server. The API key needs the album.read,
// person.read, tag.read and asset.view permissions.
type Client struct {
	BaseURL string // e.g. http://192.168.1.112:2283
	APIKey  string
	HTTP    *http.Client // nil uses a client with a 15s timeout
}

type Album struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	// Cover is the asset ID of the album's cover photo, if it has one.
	Cover string `json:"cover,omitempty"`
}

type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Tag struct {
	ID   string `json:"id"`
	Name string `json:"name"` // full path, e.g. "Trips/Italy"
}

// Error is a non-2xx answer from Immich.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("immich: HTTP %d", e.Status)
	}
	return fmt.Sprintf("immich: HTTP %d: %s", e.Status, e.Message)
}

var defaultHTTP = &http.Client{Timeout: 15 * time.Second}

const (
	peoplePageSize = 1000
	maxPeoplePages = 20
	maxListBytes   = 32 << 20
)

// get sends an authenticated GET. The caller closes the body.
func (c *Client) get(ctx context.Context, path string, query url.Values) (*http.Response, error) {
	u := strings.TrimRight(c.BaseURL, "/") + "/api" + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", c.APIKey)
	req.Header.Set("Accept", "application/json, */*")
	client := c.HTTP
	if client == nil {
		client = defaultHTTP
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer resp.Body.Close()
		var body struct {
			Message any `json:"message"` // a string, or a list of them
		}
		json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body)
		e := &Error{Status: resp.StatusCode}
		switch m := body.Message.(type) {
		case string:
			e.Message = m
		case []any:
			if len(m) > 0 {
				e.Message = fmt.Sprint(m[0])
			}
		}
		return nil, e
	}
	return resp, nil
}

func (c *Client) getJSON(ctx context.Context, path string, query url.Values, v any) error {
	resp, err := c.get(ctx, path, query)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxListBytes)).Decode(v); err != nil {
		return fmt.Errorf("immich: %s: %w", path, err)
	}
	return nil
}

// Albums lists the albums the key's user owns or has been shared.
func (c *Client) Albums(ctx context.Context) ([]Album, error) {
	var raw []struct {
		ID         string `json:"id"`
		AlbumName  string `json:"albumName"`
		AssetCount int    `json:"assetCount"`
		Cover      string `json:"albumThumbnailAssetId"`
	}
	if err := c.getJSON(ctx, "/albums", nil, &raw); err != nil {
		return nil, err
	}
	albums := make([]Album, 0, len(raw))
	for _, a := range raw {
		albums = append(albums, Album{ID: a.ID, Name: a.AlbumName, Count: a.AssetCount, Cover: a.Cover})
	}
	return albums, nil
}

// People lists the people who have been given a name, in Immich's order
// (most photos first). Unnamed faces are left out: there would be no way to
// tell them apart in a list.
func (c *Client) People(ctx context.Context) ([]Person, error) {
	people := []Person{}
	for page := 1; page <= maxPeoplePages; page++ {
		var raw struct {
			People []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"people"`
			HasNextPage bool `json:"hasNextPage"`
		}
		query := url.Values{"page": {strconv.Itoa(page)}, "size": {strconv.Itoa(peoplePageSize)}}
		if err := c.getJSON(ctx, "/people", query, &raw); err != nil {
			return nil, err
		}
		for _, p := range raw.People {
			if strings.TrimSpace(p.Name) != "" {
				people = append(people, Person{ID: p.ID, Name: p.Name})
			}
		}
		if !raw.HasNextPage {
			break
		}
	}
	return people, nil
}

func (c *Client) Tags(ctx context.Context) ([]Tag, error) {
	var raw []struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	if err := c.getJSON(ctx, "/tags", nil, &raw); err != nil {
		return nil, err
	}
	tags := make([]Tag, 0, len(raw))
	for _, t := range raw {
		name := t.Value
		if name == "" {
			name = t.Name
		}
		tags = append(tags, Tag{ID: t.ID, Name: name})
	}
	return tags, nil
}

// PersonThumbnail fetches a person's face crop. The caller closes the body.
func (c *Client) PersonThumbnail(ctx context.Context, id string) (*http.Response, error) {
	return c.get(ctx, "/people/"+url.PathEscape(id)+"/thumbnail", nil)
}

// AssetThumbnail fetches the small preview of a photo. The caller closes the
// body.
func (c *Client) AssetThumbnail(ctx context.Context, id string) (*http.Response, error) {
	return c.get(ctx, "/assets/"+url.PathEscape(id)+"/thumbnail", url.Values{"size": {"thumbnail"}})
}
