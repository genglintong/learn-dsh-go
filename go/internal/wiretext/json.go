// Package wiretext formats text with the JavaScript conventions used by DSH.
package wiretext

import (
	"bytes"
	"encoding/json"
	"strings"
)

// JSON writes ordinary values without HTML escaping and keeps line separators.
func JSON(value any) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	quoted := strings.TrimSuffix(out.String(), "\n")
	if !strings.Contains(quoted, `\u2028`) && !strings.Contains(quoted, `\u2029`) {
		return quoted
	}
	// JSON.stringify leaves these separators literal. Skip escaped backslashes
	// so that strings containing the six-character spellings stay unchanged.
	var exact strings.Builder
	for i := 0; i < len(quoted); {
		if quoted[i] != '\\' {
			exact.WriteByte(quoted[i])
			i++
			continue
		}
		switch {
		case strings.HasPrefix(quoted[i:], `\u2028`):
			exact.WriteRune('\u2028')
			i += 6
		case strings.HasPrefix(quoted[i:], `\u2029`):
			exact.WriteRune('\u2029')
			i += 6
		default:
			exact.WriteString(quoted[i : i+2])
			i += 2
		}
	}
	return exact.String()
}
