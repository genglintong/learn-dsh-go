package learn

import (
	"github.com/rivo/uniseg"
	"strings"
	"unicode"
)

func SafeBadge(raw string) string {
	for _, r := range raw {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ""
		}
	}
	text := strings.TrimSpace(raw)
	if uniseg.GraphemeClusterCount(text) > 12 {
		return ""
	}
	return text
}
