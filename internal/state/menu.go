package state

import "strings"

// Theme is a visual style for the menu widget. The matching CSS lives in
// web/src/menu-themes.css.
type Theme struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

const DefaultTheme = "classic"

var Themes = []Theme{
	{ID: "classic", Label: "Classic"},
	{ID: "bistro", Label: "Bistro"},
	{ID: "noir", Label: "Noir"},
	{ID: "chalkboard", Label: "Chalkboard"},
	{ID: "diner", Label: "Diner"},
}

func ValidTheme(id string) bool {
	for _, t := range Themes {
		if t.ID == id {
			return true
		}
	}
	return false
}

// MaxMenuImages is how many images the menu's gallery can lay out.
const MaxMenuImages = 6

// Menu is stored as free text and parsed for the display.
//
//	# Heading        starts a section
//	Item - note      an item, with an optional note after " - "
//
// Images are URLs: either remote (http/https) or paths to uploaded media.
type Menu struct {
	Title    string        `json:"title"`
	Text     string        `json:"text"`
	Theme    string        `json:"theme"`
	Images   []string      `json:"images"`
	Sections []MenuSection `json:"sections"`
}

// MenuPatch changes the menu. Nil fields are left as they are.
type MenuPatch struct {
	Title  *string
	Text   *string
	Theme  *string
	Images *[]string
}

type MenuSection struct {
	Heading string     `json:"heading"`
	Items   []MenuItem `json:"items"`
}

type MenuItem struct {
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

func ParseMenu(text string) []MenuSection {
	sections := []MenuSection{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
			sections = append(sections, MenuSection{Heading: heading, Items: []MenuItem{}})
			continue
		}
		item := MenuItem{Name: line}
		if name, note, ok := strings.Cut(line, " - "); ok {
			item = MenuItem{Name: strings.TrimSpace(name), Note: strings.TrimSpace(note)}
		}
		if len(sections) == 0 {
			sections = append(sections, MenuSection{Items: []MenuItem{}})
		}
		last := &sections[len(sections)-1]
		last.Items = append(last.Items, item)
	}
	return sections
}
