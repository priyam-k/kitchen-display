package kiosk

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Settings maps a Kiosk query parameter to its values. A parameter that is
// absent is left to Kiosk's own configuration.
type Settings map[string][]string

// ErrInvalid wraps every validation failure.
var ErrInvalid = errors.New("invalid photo settings")

const (
	maxValues  = 100
	maxTextLen = 64
)

var (
	fields = func() map[string]Field {
		m := map[string]Field{}
		for _, tab := range Tabs {
			for _, section := range tab.Sections {
				for _, f := range section.Fields {
					m[f.Param] = f
				}
			}
		}
		return m
	}()
	uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// IsID reports whether s looks like an Immich ID.
func IsID(s string) bool { return uuidRe.MatchString(s) }

// UnmarshalJSON accepts, for each parameter, a string, number or boolean, a
// list of those, or null (same as leaving it out). The result still has to
// pass Normalize.
func (s *Settings) UnmarshalJSON(data []byte) error {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	out := Settings{}
	for param, v := range raw {
		list, ok := v.([]any)
		if !ok {
			list = []any{v}
		}
		values := []string{}
		for _, item := range list {
			switch x := item.(type) {
			case nil:
			case string:
				values = append(values, x)
			case bool:
				values = append(values, strconv.FormatBool(x))
			case float64:
				values = append(values, strconv.FormatFloat(x, 'f', -1, 64))
			default:
				return fmt.Errorf("%s: unsupported value", param)
			}
		}
		out[param] = values
	}
	*s = out
	return nil
}

// Normalize trims and checks settings against the known fields. The returned
// settings hold every parameter that passed, without empty ones; the error
// (wrapping ErrInvalid) describes the first that didn't.
func Normalize(in Settings) (Settings, error) {
	out := Settings{}
	var first error
	for param, raw := range in {
		values, err := normalizeField(param, raw)
		if err != nil {
			if first == nil || err.Error() < first.Error() { // stable across map order
				first = err
			}
			continue
		}
		if len(values) > 0 {
			out[param] = values
		}
	}
	return out, first
}

func normalizeField(param string, raw []string) ([]string, error) {
	fail := func(format string, args ...any) ([]string, error) {
		return nil, fmt.Errorf("%w: %s: %s", ErrInvalid, param, fmt.Sprintf(format, args...))
	}
	f, ok := fields[param]
	if !ok {
		return fail("unknown setting")
	}
	values := []string{}
	seen := map[string]bool{}
	for _, v := range raw {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		values = append(values, v)
	}
	many := f.Kind == KindMulti || f.Kind == KindAlbums || f.Kind == KindPeople || f.Kind == KindTags
	if !many && len(values) > 1 {
		return fail("takes one value")
	}
	if len(values) > maxValues {
		return fail("at most %d values", maxValues)
	}
	for _, v := range values {
		switch f.Kind {
		case KindToggle:
			if v != "true" && v != "false" {
				return fail("must be true or false")
			}
		case KindChoice, KindMulti:
			if !hasOption(f, v) {
				return fail("%q is not one of the choices", v)
			}
		case KindNumber:
			n, err := strconv.Atoi(v)
			if err != nil {
				return fail("must be a whole number")
			}
			if f.Min != nil && n < *f.Min {
				return fail("must be at least %d", *f.Min)
			}
			if f.Max != nil && n > *f.Max {
				return fail("must be at most %d", *f.Max)
			}
		case KindText:
			if len(v) > maxTextLen || strings.ContainsFunc(v, func(r rune) bool { return r < ' ' || r == 0x7f }) {
				return fail("must be plain text of at most %d characters", maxTextLen)
			}
		case KindAlbums, KindPeople, KindTags:
			if !IsID(v) && !hasOption(f, v) {
				return fail("%q is not an Immich ID", v)
			}
		}
	}
	return values, nil
}

func hasOption(f Field, value string) bool {
	for _, o := range f.Options {
		if o.Value == value {
			return true
		}
	}
	return false
}

// BuildURL returns the Kiosk address with the settings applied. Parameters
// already in base (a password, say) are kept unless a setting replaces them.
func BuildURL(base string, s Settings) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%q is not an http(s) address", base)
	}
	if u.Path == "" {
		u.Path = "/"
	}
	q := u.Query()
	for param, values := range s {
		q[param] = values
	}
	u.RawQuery = q.Encode() // sorted by parameter, so the address is stable
	return u.String(), nil
}
