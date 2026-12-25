package state

// Subject is a kind of nature photo to show. Query is what is searched for.
type Subject struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Query string `json:"-"`
}

const DefaultSubject = "nature"

var Subjects = []Subject{
	{ID: "nature", Label: "A bit of everything", Query: "nature landscape"},
	{ID: "mountains", Label: "Mountains", Query: "mountains"},
	{ID: "forest", Label: "Forests", Query: "forest"},
	{ID: "ocean", Label: "Ocean and coast", Query: "ocean coast"},
	{ID: "water", Label: "Lakes and waterfalls", Query: "lake waterfall"},
	{ID: "flowers", Label: "Flowers", Query: "wildflowers"},
	{ID: "wildlife", Label: "Wildlife", Query: "wildlife animals"},
	{ID: "sky", Label: "Night sky", Query: "night sky stars"},
}

func FindSubject(id string) (Subject, bool) {
	for _, s := range Subjects {
		if s.ID == id {
			return s, true
		}
	}
	return Subject{}, false
}

// Seconds each nature photo may stay on screen.
const (
	MinNatureSeconds = 10
	MaxNatureSeconds = 3600
)

// Nature is the settings of the nature scenes.
type Nature struct {
	Subject string `json:"subject"`
	Seconds int    `json:"seconds"`
	Clock   bool   `json:"clock"`
}

var defaultNature = Nature{Subject: DefaultSubject, Seconds: 60, Clock: true}

// NaturePatch changes the fields that are set.
type NaturePatch struct {
	Subject *string `json:"subject"`
	Seconds *int    `json:"seconds"`
	Clock   *bool   `json:"clock"`
}

func validNatureSeconds(n int) bool { return n >= MinNatureSeconds && n <= MaxNatureSeconds }

// UpdateNature applies the non-nil fields of patch.
func (s *Store) UpdateNature(patch NaturePatch) error {
	if patch.Subject != nil {
		if _, ok := FindSubject(*patch.Subject); !ok {
			return ErrUnknownSubject
		}
	}
	if patch.Seconds != nil && !validNatureSeconds(*patch.Seconds) {
		return ErrNatureSeconds
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if patch.Subject != nil {
		s.p.Nature.Subject = *patch.Subject
	}
	if patch.Seconds != nil {
		s.p.Nature.Seconds = *patch.Seconds
	}
	if patch.Clock != nil {
		s.p.Nature.Clock = *patch.Clock
	}
	return s.commitLocked()
}
