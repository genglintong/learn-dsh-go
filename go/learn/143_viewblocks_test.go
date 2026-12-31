package learn

import (
	"testing"
)

func Test143View(t *testing.T) {
	body, called := ExportBlocks([]ExportBlock{{"reasoning", "omit"}, {"text", "price"}, {"file", "p.txt"}, {"tool-call", "lookup"}})
	if !called || body != "price\n\n[p.txt]" {
		t.Fatal(body, called)
	}
	if body, called := ExportBlocks([]ExportBlock{{"image", "a.png"}, {"text", ""}}); called || body != "[a.png]" {
		t.Fatal(body)
	}
}
