// Package kiosk describes the Immich Kiosk settings the display can change.
// Kiosk reads its settings from the query string of its address, so applying
// them means building the right address for the photos iframe.
//
// The list mirrors Kiosk's own URL builder (/url-builder/extended, Kiosk
// 0.48). It is the single definition: the server validates against it and the
// control page builds its form from it.
package kiosk

type Kind string

const (
	KindToggle Kind = "toggle" // true or false
	KindChoice Kind = "choice" // one of Options
	KindMulti  Kind = "multi"  // any of Options
	KindNumber Kind = "number" // whole number within Min..Max
	KindText   Kind = "text"   // short free text
	KindAlbums Kind = "albums" // Immich album IDs, or one of Options (keywords)
	KindPeople Kind = "people" // Immich person IDs
	KindTags   Kind = "tags"   // Immich tag IDs
)

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Field is one Kiosk setting. Param is its name in the query string. A field
// that isn't set is left out of the address, so Kiosk uses its own default.
type Field struct {
	Param       string   `json:"param"`
	Label       string   `json:"label"`
	Help        string   `json:"help,omitempty"`
	Kind        Kind     `json:"kind"`
	Options     []Option `json:"options,omitempty"`
	Min         *int     `json:"min,omitempty"`
	Max         *int     `json:"max,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	// Unit is what a number counts, for showing next to it.
	Unit string `json:"unit,omitempty"`
}

type Section struct {
	Label  string  `json:"label"`
	Help   string  `json:"help,omitempty"`
	Fields []Field `json:"fields"`
}

type Tab struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	Sections []Section `json:"sections"`
}

func toggle(param, label, help string) Field {
	return Field{Param: param, Label: label, Help: help, Kind: KindToggle}
}

func choice(param, label, help string, values ...string) Field {
	return Field{Param: param, Label: label, Help: help, Kind: KindChoice, Options: plain(values)}
}

func number(param, label, help, unit string, min, max int) Field {
	f := Field{Param: param, Label: label, Help: help, Kind: KindNumber, Unit: unit, Min: &min}
	if max > min {
		f.Max = &max
	}
	return f
}

// plain makes options whose label is the value, capitalised.
func plain(values []string) []Option {
	opts := make([]Option, len(values))
	for i, v := range values {
		label := v
		if label != "" && label[0] >= 'a' && label[0] <= 'z' {
			label = string(label[0]-'a'+'A') + label[1:]
		}
		opts[i] = Option{Value: v, Label: label}
	}
	return opts
}

// Tabs is every supported setting, grouped the way the control page shows it.
var Tabs = []Tab{
	{ID: "source", Label: "Source", Sections: []Section{
		{Label: "Albums", Fields: []Field{
			{Param: "album", Label: "Albums", Kind: KindAlbums,
				Help: "Show photos from these albums.",
				Options: []Option{
					{Value: "all", Label: "All albums"},
					{Value: "owned", Label: "Owned albums"},
					{Value: "shared", Label: "Shared albums"},
					{Value: "favorites", Label: "Favorites"},
				}},
			{Param: "exclude_album", Label: "Excluded albums", Kind: KindAlbums,
				Help: "Never show photos from these albums."},
			choice("album_order", "Album order", "The order photos from an album are shown in.",
				"random", "newest", "oldest"),
		}},
		{Label: "People", Fields: []Field{
			{Param: "person", Label: "People", Kind: KindPeople, Help: "Show photos of these people."},
			toggle("require_all_people", "Require all people",
				"Only show photos where all the selected people appear together."),
			{Param: "exclude_person", Label: "Excluded people", Kind: KindPeople,
				Help: "Never show photos of these people."},
		}},
		{Label: "Tags", Fields: []Field{
			{Param: "tag", Label: "Tags", Kind: KindTags, Help: "Show photos with these tags."},
			{Param: "exclude_tag", Label: "Excluded tags", Kind: KindTags,
				Help: "Never show photos with these tags."},
		}},
		{Label: "Filters", Fields: []Field{
			number("rating", "Rating", "Only show photos with this star rating. -1 shows any.", "", -1, 5),
			toggle("memories", "Memories", "Show memories (photos from this day in past years)."),
			number("past_memory_days", "Past memory days",
				"Also include memories from the last few days. 0 shows only today's.", "days", 0, 360),
			toggle("show_archived", "Include archived", "Allow archived photos to be shown."),
		}},
		{Label: "Video", Fields: []Field{
			toggle("show_videos", "Show videos", ""),
			toggle("live_photos", "Live photos", "Play live photos."),
			number("live_photo_loop_delay", "Live photo loop delay",
				"The pause between replays of a live photo.", "sec", 0, 0),
			toggle("show_animated_gifs", "Show animated GIFs", ""),
		}},
	}},
	{ID: "slideshow", Label: "Slideshow", Sections: []Section{
		{Label: "Timing", Fields: []Field{
			number("duration", "Duration", "How long each photo stays on screen.", "sec", 0, 0),
			choice("transition", "Transition", "How one photo changes to the next.",
				"none", "fade", "cross-fade"),
		}},
		{Label: "Layout", Fields: []Field{
			choice("layout", "Layout", "How photos are arranged on the screen.",
				"single", "portrait", "landscape", "splitview", "splitview-landscape"),
			choice("image_fit", "Image fit", "How a photo fits its space.", "none", "contain", "cover"),
			choice("image_effect", "Image effect", "Slow movement while a photo is shown.",
				"none", "zoom", "smart-zoom"),
			number("image_effect_amount", "Image effect amount",
				"How strong the effect is. 100 is no movement.", "%", 100, 0),
		}},
		{Label: "Quality", Fields: []Field{
			toggle("optimize_images", "Optimize", "Scale photos to fit the screen."),
			toggle("use_original_image", "Use original image",
				"Use the original file instead of Immich's optimized version."),
		}},
	}},
	{ID: "overlay", Label: "On screen", Sections: []Section{
		{Label: "Clock", Fields: []Field{
			toggle("show_time", "Show time", "Show the current time."),
			{Param: "time_format", Label: "Time format", Kind: KindChoice,
				Options: []Option{{Value: "24", Label: "24 hour"}, {Value: "12", Label: "12 hour"}}},
			toggle("show_am_pm", "Show AM/PM", "With the 12 hour format."),
			toggle("show_date", "Show date", "Show the current date."),
			{Param: "date_format", Label: "Date format", Kind: KindText, Placeholder: "DD/MM/YYYY"},
			choice("clock_source", "Clock source", "Whose clock to show: this display's or the Kiosk server's.",
				"client", "server"),
		}},
		{Label: "Photo details", Fields: []Field{
			toggle("show_image_date", "Date taken", ""),
			{Param: "image_date_format", Label: "Date taken format", Kind: KindText, Placeholder: "YYYY-MM-DD"},
			toggle("show_image_time", "Time taken", ""),
			{Param: "image_time_format", Label: "Time taken format", Kind: KindChoice,
				Options: []Option{{Value: "24", Label: "24 hour"}, {Value: "12", Label: "12 hour"}}},
			toggle("show_image_description", "Description", ""),
			toggle("show_album_name", "Album name", ""),
			toggle("show_person_name", "Person name", ""),
			toggle("show_person_age", "Person age", ""),
			toggle("show_owner", "Owner", ""),
			toggle("show_image_rating", "Star rating", ""),
			toggle("show_image_camera", "Camera", ""),
			toggle("show_image_exif", "EXIF", "Aperture, shutter speed, ISO and focal length."),
			toggle("show_image_qr", "QR code", "A QR code linking to the photo in Immich."),
			toggle("show_image_id", "Immich ID", ""),
		}},
		{Label: "Location", Fields: []Field{
			toggle("show_image_location", "Location", "Where the photo was taken."),
			toggle("image_location_hide_city", "Hide city", ""),
			toggle("image_location_hide_state", "Hide state", ""),
			toggle("image_location_hide_country", "Hide country", ""),
		}},
		{Label: "Interface", Fields: []Field{
			choice("theme", "Theme", "The style of the text over photos.", "fade", "solid", "bubble"),
			number("font_size", "Font size", "Size of the text over photos. 100 is normal.", "%", 100, 0),
			toggle("show_progress_bar", "Progress bar", "Show the time left for the current photo."),
			choice("progress_bar_position", "Progress bar position", "", "top", "bottom"),
		}},
	}},
	{ID: "advanced", Label: "Advanced", Sections: []Section{
		{Label: "Burn-in protection", Fields: []Field{
			number("burn_in_interval", "Interval", "Time between protection cycles. 0 turns it off.", "min", 0, 0),
			number("burn_in_duration", "Duration", "How long each cycle lasts.", "sec", 1, 0),
			number("burn_in_opacity", "Opacity", "How far the text dims during a cycle.", "%", 0, 100),
		}},
		{Label: "Controls", Fields: []Field{
			toggle("hide_cursor", "Hide cursor", ""),
			toggle("show_clear_cache_button", "Clear cache button",
				"Show a menu button that clears the Kiosk server's cache."),
		}},
		{Label: "More information overlay",
			Help: "The panel Kiosk opens when a photo is tapped. Only useful on a touch screen.",
			Fields: []Field{
				toggle("more_info_display", "Enable overlay", ""),
				toggle("more_info_show_asset_link", "Asset link", ""),
				toggle("more_info_show_qr_code", "QR code", ""),
				toggle("more_info_show_rating", "Rating", ""),
				toggle("more_info_show_like_button", "Like button", ""),
				{Param: "more_info_like_button_action", Label: "Like button action", Kind: KindMulti,
					Options: []Option{{Value: "favorite", Label: "Favorite"}, {Value: "album", Label: "Album"}}},
				toggle("more_info_show_hide_button", "Hide button", ""),
				{Param: "more_info_hide_button_action", Label: "Hide button action", Kind: KindMulti,
					Options: []Option{{Value: "tag", Label: "Tag"}, {Value: "archive", Label: "Archive"}}},
			}},
	}},
}
