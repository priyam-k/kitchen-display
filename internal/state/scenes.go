package state

// Scene is a fixed layout: an ordered, top-to-bottom stack of widgets on the
// portrait display. The matching CSS lives in web/src/display.css.
type Scene struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Widgets []string `json:"widgets"`
}

const DefaultScene = "photos"

var Scenes = []Scene{
	{ID: "photos", Label: "Photos", Widgets: []string{"photos"}},
	{ID: "photos-weather", Label: "Photos + weather", Widgets: []string{"photos", "weather"}},
	{ID: "photos-menu", Label: "Photos + menu", Widgets: []string{"photos", "menu"}},
	{ID: "board", Label: "Photos + menu + weather", Widgets: []string{"photos", "menu", "weather"}},
	{ID: "nature", Label: "Nature", Widgets: []string{"nature"}},
	{ID: "nature-weather", Label: "Nature + weather", Widgets: []string{"nature", "weather"}},
	{ID: "nature-menu", Label: "Nature + menu", Widgets: []string{"nature", "menu"}},
	{ID: "nature-board", Label: "Nature + menu + weather", Widgets: []string{"nature", "menu", "weather"}},
	{ID: "menu", Label: "Menu + weather", Widgets: []string{"menu", "weather"}},
	{ID: "web", Label: "Website", Widgets: []string{"web"}},
}

func ValidScene(id string) bool {
	for _, s := range Scenes {
		if s.ID == id {
			return true
		}
	}
	return false
}
