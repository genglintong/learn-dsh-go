package learn

import "encoding/json"

// Use simple filenames in this exercise. The SDK also handles HTML and
// Unicode line separators, whose JSON escaping varies across encoders.
type PathCard struct {
	Shape     string   `json:"shape"`
	Paths     []string `json:"paths"`
	Truncated bool     `json:"truncated"`
	Total     int      `json:"total"`
}

func (p PathCard) Size() int { b, _ := json.Marshal(p); return len(b) }

// A soft limit applies to the whole card. Do not change the model's page.
func BoundCard(page []string, total, limit int) PathCard {
	card := PathCard{"paths", page, len(page) < total, total}
	if card.Size() <= limit {
		return card
	}
	card.Truncated = true
	for len(card.Paths) > 1 && card.Size() > limit {
		card.Paths = card.Paths[:len(card.Paths)-1]
	}
	return card
}
