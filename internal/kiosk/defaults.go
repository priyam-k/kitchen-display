package kiosk

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// stock is what Kiosk 0.48 uses for each setting when its own config says
// nothing. Settings without an entry (the lists, the date formats for
// photos) have no fixed default.
var stock = Settings{
	"album_order":                  {"random"},
	"require_all_people":           {"false"},
	"rating":                       {"-1"},
	"memories":                     {"false"},
	"past_memory_days":             {"0"},
	"show_archived":                {"false"},
	"show_videos":                  {"false"},
	"live_photos":                  {"false"},
	"live_photo_loop_delay":        {"0"},
	"show_animated_gifs":           {"false"},
	"duration":                     {"60"},
	"transition":                   {"none"},
	"layout":                       {"single"},
	"image_fit":                    {"contain"},
	"image_effect":                 {"none"},
	"image_effect_amount":          {"120"},
	"optimize_images":              {"false"},
	"use_original_image":           {"false"},
	"show_time":                    {"false"},
	"time_format":                  {"24"},
	"show_am_pm":                   {"true"},
	"show_date":                    {"false"},
	"date_format":                  {"YYYY/MM/DD"},
	"clock_source":                 {"client"},
	"show_image_date":              {"false"},
	"show_image_time":              {"false"},
	"show_image_description":       {"false"},
	"show_album_name":              {"false"},
	"show_person_name":             {"false"},
	"show_person_age":              {"false"},
	"show_owner":                   {"false"},
	"show_image_rating":            {"false"},
	"show_image_camera":            {"false"},
	"show_image_exif":              {"false"},
	"show_image_qr":                {"false"},
	"show_image_id":                {"false"},
	"show_image_location":          {"false"},
	"image_location_hide_city":     {"false"},
	"image_location_hide_state":    {"false"},
	"image_location_hide_country":  {"false"},
	"theme":                        {"fade"},
	"font_size":                    {"100"},
	"show_progress_bar":            {"false"},
	"progress_bar_position":        {"top"},
	"burn_in_interval":             {"0"},
	"burn_in_duration":             {"30"},
	"burn_in_opacity":              {"70"},
	"hide_cursor":                  {"false"},
	"show_clear_cache_button":      {"false"},
	"more_info_display":            {"true"},
	"more_info_show_asset_link":    {"true"},
	"more_info_show_qr_code":       {"true"},
	"more_info_show_rating":        {"true"},
	"more_info_show_like_button":   {"true"},
	"more_info_like_button_action": {"favorite"},
	"more_info_show_hide_button":   {"true"},
	"more_info_hide_button_action": {"tag"},
}

// StockDefaults returns Kiosk's built-in defaults.
func StockDefaults() Settings {
	out := make(Settings, len(stock))
	for param, values := range stock {
		out[param] = append([]string{}, values...)
	}
	return out
}

// configNames maps the config keys that differ from their query parameter.
// Every other key matches once nested keys are joined with "_"
// (more_info.show.rating is more_info_show_rating).
var configNames = map[string]string{
	"albums":          "album",
	"people":          "person",
	"tags":            "tag",
	"excluded_albums": "exclude_album",
	"excluded_people": "exclude_person",
	"excluded_tags":   "exclude_tag",
}

// ParseConfig reads the effective configuration a Kiosk instance reports at
// /config and returns the settings in it that this package knows, as query
// parameters. It understands the YAML Kiosk writes there (nested maps,
// scalars and lists of scalars), not YAML in general. Anything unknown or
// invalid is skipped.
func ParseConfig(yaml []byte) Settings {
	raw := Settings{}
	type level struct {
		indent int
		path   string
	}
	var stack []level // the maps the current line is nested in
	var list string   // the key a "- item" line belongs to
	listIndent := -1

	for _, line := range strings.Split(string(yaml), "\n") {
		text := strings.TrimSpace(line)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))

		if item, ok := strings.CutPrefix(text, "-"); ok {
			item = strings.TrimSpace(item)
			// Only lists of plain values matter; an item that is itself a
			// map ("- name: x") belongs to settings this package lacks.
			if list != "" && indent >= listIndent && !strings.Contains(item, ": ") && !strings.HasSuffix(item, ":") {
				raw[list] = append(raw[list], unquote(item))
			} else {
				list = ""
			}
			continue
		}

		key, value, ok := strings.Cut(text, ":")
		if !ok {
			continue
		}
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		path := strings.TrimSpace(key)
		if len(stack) > 0 {
			path = stack[len(stack)-1].path + "_" + path
		}
		value = strings.TrimSpace(value)
		list = ""
		switch {
		case value == "":
			// Either a nested map or a list on the following lines.
			stack = append(stack, level{indent, path})
			list, listIndent = path, indent
		case value == "[]" || value == "{}":
		case strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]"):
			for _, item := range strings.Split(value[1:len(value)-1], ",") {
				raw[path] = append(raw[path], unquote(strings.TrimSpace(item)))
			}
		default:
			raw[path] = []string{unquote(value)}
		}
	}

	out := Settings{}
	for key, values := range raw {
		param := key
		if renamed, ok := configNames[key]; ok {
			param = renamed
		}
		if clean, err := normalizeField(param, values); err == nil && len(clean) > 0 {
			out[param] = clean
		}
	}
	return out
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// FetchDefaults asks the Kiosk at base for its effective configuration and
// returns what each setting falls back to there: Kiosk's own config where it
// says something, the stock default otherwise. It fails if Kiosk can't be
// reached or has its /config page turned off.
func FetchDefaults(ctx context.Context, client *http.Client, base string) (Settings, error) {
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/config"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kiosk config: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	live := ParseConfig(body)
	// A page that isn't Kiosk's config (a login page, say) has none of this.
	if len(live) == 0 {
		return nil, fmt.Errorf("kiosk config: no settings found")
	}
	defaults := StockDefaults()
	for param, values := range live {
		defaults[param] = values
	}
	return defaults, nil
}
