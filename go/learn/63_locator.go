package learn

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

// Encode just the suggested filename. The storage root and unique prefix
// belong to the host. The encoding must distinguish ~ from an escape.
func SuggestedName(raw string) string {
	if raw == "" {
		return "~"
	}
	var b strings.Builder
	for _, unit := range utf16.Encode([]rune(raw)) {
		if unit >= 'a' && unit <= 'z' || unit >= 'A' && unit <= 'Z' || unit >= '0' && unit <= '9' || unit == '_' || unit == '-' || unit == '.' && raw != "." && raw != ".." {
			b.WriteByte(byte(unit))
		} else {
			fmt.Fprintf(&b, "~%04X", unit)
		}
	}
	return b.String()
}
