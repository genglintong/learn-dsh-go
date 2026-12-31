package learn

import (
	"reflect"
	"testing"
)

func Test386Tree(t *testing.T) {
	v := map[string]any{"货架": []any{3, "甲乙", []any{true}}}
	want := map[string]any{"货": []any{3, "甲", "…"}}
	if got := PreviewTree(v, 3, 2); !reflect.DeepEqual(got, want) {
		t.Error(got)
	}
	if got := PreviewTree(v, 3, 0); got != "…" {
		t.Error(got)
	}
	if _, ok := v["货架"]; !ok {
		t.Error("改了原值")
	}
}
