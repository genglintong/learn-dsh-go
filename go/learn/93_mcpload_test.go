package learn

import (
	"slices"
	"testing"
)

func Test93NoPartialRegistration(t *testing.T) {
	offered := map[string]bool{"lookup": true, "label.price": true}
	loaded := map[string]bool{"label.price": true}
	if _, _, ok := LoadSelection(offered, loaded, []string{"lookup", "other"}); ok || loaded["lookup"] {
		t.Fatal("a rejected batch granted a new tool")
	}
	added, old, ok := LoadSelection(offered, loaded, []string{"lookup", "lookup", "label.price"})
	if !ok || !slices.Equal(added, []string{"lookup"}) || !slices.Equal(old, []string{"label.price"}) || !loaded["lookup"] {
		t.Fatal("track existing tools separately from this batch")
	}
	if _, _, ok := LoadSelection(offered, loaded, nil); ok {
		t.Fatal("empty selection")
	}
}
