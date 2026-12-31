package learn

import "strings"

type ExportBlock struct{ Kind, Value string }

func ExportBlocks(blocks []ExportBlock) (string, bool) {
	parts := []string{}
	called := false
	for _, b := range blocks {
		switch b.Kind {
		case "text":
			if b.Value != "" {
				parts = append(parts, b.Value)
			}
		case "image", "file":
			parts = append(parts, "["+b.Value+"]")
		case "tool-call":
			called = true
		}
	}
	return strings.Join(parts, "\n\n"), called
}
