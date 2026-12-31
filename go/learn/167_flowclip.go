package learn

import "unicode/utf16"

func PreviewJSON(text string, limit int) (string, int) {
	units := utf16.Encode([]rune(text))
	n := min(max(0, limit), len(units))
	head := string(utf16.Decode(units[:n]))
	return head, len(units) - n
}
