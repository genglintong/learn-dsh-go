package learn

import (
	"testing"
)

func Test125Projection(t *testing.T) {
	blocks := []SearchBlock{{"reasoning", "not searchable", ""}, {"text", " apple ", ""}, {"tool-call", " {} ", "read"}, {"image", "bytes", ""}, {"unknown", "hidden", ""}}
	if got := IndexWords(blocks); got != "apple\nread\n{}" {
		t.Fatal(got)
	}
	if IndexWords([]SearchBlock{{"text", "   ", ""}, {"reasoning", "unused", ""}}) != "" {
		t.Fatal("empty document")
	}
}
