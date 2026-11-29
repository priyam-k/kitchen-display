package state

import "strings"

// Menu is stored as free text and parsed for the display.
//
//	# Heading        starts a section
//	Item - note      an item, with an optional note after " - "
type Menu struct {
	Title    string        `json:"title"`
	Text     string        `json:"text"`
	Sections []MenuSection `json:"sections"`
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
