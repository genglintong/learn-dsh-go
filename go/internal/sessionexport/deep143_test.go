package sessionexport

import (
	"testing"
)

func TestDeep143Blocks(t *testing.T) {
	ref := Object{"name": "  unit ]\n  a", "width": 2, "height": 3, "bytes": 7}
	body, called := visible([]any{
		Object{"type": "reasoning", "text": "hidden"}, Object{"type": "text", "text": "total"},
		Object{"type": "image", "attachment": ref}, Object{"type": "file", "attachment": Object{"bytes": 3}}, Object{"type": "tool-call"},
	})
	if !called || body != "total\n\n[Image: unit \\] a (2×3, 7 bytes)]\n\n[File: attachment (3 bytes)]" {
		t.Fatal(body, called)
	}
	if s, b := visible(nil); s != "" || b {
		t.Fatal(s, b)
	}
}
