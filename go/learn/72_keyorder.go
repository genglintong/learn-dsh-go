package learn

import (
	"encoding/json"
	"strings"
)

// Limit this exercise to ASCII property names and ordinary JSON values.
// encoding/json sorts map keys and keeps the order of array elements.
func SameCall(a, b string) bool {
	normalize := func(raw string) (string, bool) {
		var args map[string]any
		if json.Unmarshal([]byte(raw), &args) != nil || args == nil {
			return "", false
		}
		var buf strings.Builder
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if enc.Encode(args) != nil {
			return "", false
		}
		return buf.String(), true
	}
	left, ok := normalize(a)
	right, valid := normalize(b)
	return ok && valid && left == right
}
