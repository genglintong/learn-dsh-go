package learn

import "strings"

// A source has two projections. The reader can inspect its snippet
// independently of the bounded text inserted into the next model call.
func QuoteSource(summary, snippet string, limit int) (model, reader string) {
	clean := strings.Join(strings.Fields(summary), " ")
	if clean == "" {
		return snippet, snippet
	}
	if _, cut := WebPrefix(clean, limit); !cut {
		return clean, snippet
	}
	if limit <= 0 {
		return "", snippet
	}
	head, _ := WebPrefix(clean, limit-1)
	return head + "…", snippet
}
