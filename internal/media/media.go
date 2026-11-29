// Package media stores uploaded images as content-addressed files, so the
// state document only ever carries short URLs, never image data.
package media

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// URLPrefix is where stored images are served from.
const URLPrefix = "/media/"

// MaxBytes is the largest image accepted, after decoding.
const MaxBytes = 8 << 20

var ErrInvalid = errors.New("invalid image")

var (
	// Only formats every browser shows in an <img>, identified by content.
	extByType = map[string]string{
		"image/jpeg": "jpg",
		"image/png":  "png",
		"image/webp": "webp",
		"image/gif":  "gif",
	}
	nameRE = regexp.MustCompile(`^[0-9a-f]{24}\.(jpg|png|webp|gif)$`)
)

type Store struct {
	dir string
}

func New(dir string) *Store {
	return &Store{dir: dir}
}

// SaveDataURI decodes a base64 data: URI, checks that it really is an image,
// stores it and returns its URL path. Saving the same image twice returns
// the same path.
func (s *Store) SaveDataURI(uri string) (string, error) {
	rest, ok := strings.CutPrefix(uri, "data:")
	if !ok {
		return "", fmt.Errorf("%w: not a data URI", ErrInvalid)
	}
	meta, payload, ok := strings.Cut(rest, ",")
	if !ok || !strings.HasSuffix(meta, ";base64") {
		return "", fmt.Errorf("%w: data URI must be base64-encoded", ErrInvalid)
	}
	if base64.StdEncoding.DecodedLen(len(payload)) > MaxBytes+2 {
		return "", fmt.Errorf("%w: larger than %d MB", ErrInvalid, MaxBytes>>20)
	}
	// Accept both padded and unpadded input.
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(payload, "="))
	if err != nil {
		return "", fmt.Errorf("%w: bad base64", ErrInvalid)
	}
	if len(data) > MaxBytes {
		return "", fmt.Errorf("%w: larger than %d MB", ErrInvalid, MaxBytes>>20)
	}
	ext, ok := extByType[http.DetectContentType(data)]
	if !ok {
		return "", fmt.Errorf("%w: must be a JPEG, PNG, WebP or GIF", ErrInvalid)
	}

	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:12]) + "." + ext
	path := filepath.Join(s.dir, name)
	if _, err := os.Stat(path); err == nil {
		return URLPrefix + name, nil
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	return URLPrefix + name, nil
}

// Has reports whether urlPath names a stored image.
func (s *Store) Has(urlPath string) bool {
	name, ok := strings.CutPrefix(urlPath, URLPrefix)
	if !ok || !nameRE.MatchString(name) {
		return false
	}
	_, err := os.Stat(filepath.Join(s.dir, name))
	return err == nil
}

// Prune deletes stored images whose URL paths are not in keep.
func (s *Store) Prune(keep []string) {
	wanted := map[string]bool{}
	for _, k := range keep {
		wanted[strings.TrimPrefix(k, URLPrefix)] = true
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && nameRE.MatchString(e.Name()) && !wanted[e.Name()] {
			os.Remove(filepath.Join(s.dir, e.Name()))
		}
	}
}

// Handler serves stored images. Names are content hashes, so responses can
// be cached forever.
func (s *Store) Handler() http.Handler {
	files := http.StripPrefix(URLPrefix, http.FileServer(http.Dir(s.dir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !nameRE.MatchString(strings.TrimPrefix(r.URL.Path, URLPrefix)) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		files.ServeHTTP(w, r)
	})
}
