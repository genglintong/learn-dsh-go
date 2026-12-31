package learn

import (
	"slices"
	"testing"
)

func Test249Inputs(t *testing.T) {
	if v, ok := CatalogInputs(nil); !ok || !slices.Equal(v, []string{"text"}) {
		t.Fatal("省略时只认文本")
	}
	for _, in := range [][]string{{}, {"text", "text"}, {"audio"}} {
		if _, ok := CatalogInputs(in); ok {
			t.Fatal("清单无效")
		}
	}
	source := []string{"image", "text"}
	got, ok := CatalogInputs(source)
	source[0] = "text"
	if !ok || !slices.Equal(got, []string{"image", "text"}) {
		t.Fatal("目录应保留独立快照")
	}
}
