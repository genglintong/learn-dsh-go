package learn

import (
	"testing"
)

func Test150Asset(t *testing.T) {
	i := ArchiveKey("image", "x", "a")
	if i == "" || i != ArchiveKey("image", "x", "b") {
		t.Fatal("duplicate image")
	}
	a, b := ArchiveKey("file", "x", "a"), ArchiveKey("file", "x", "b")
	if a == b || a == i || a == "" || b == "" {
		t.Fatal("lost name")
	}
	for _, s := range []string{"", "../data", "..", "a\\b", "z\x00k"} {
		if ArchiveKey("file", "x", s) != "" {
			t.Fatal("invalid leaf")
		}
	}
}
