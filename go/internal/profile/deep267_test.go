package profile

import (
	"context"
	"slices"
	"testing"
)

func TestDeep267Publication(t *testing.T) {
	o := setup(t)
	var seen []string
	o.Reconcile = func(ctx context.Context, items []Row) error {
		v, _ := config(unique(items)["shelf"]["config"])["label"].(string)
		seen = append(seen, v)
		if v == "broken" {
			return ErrActivation
		}
		return nil
	}
	e := start(t, o)
	err := e.Edit(t.Context(), "shelf", set(Row{"label": "broken"}))
	if err != ErrActivation || !slices.Equal(seen, []string{"base", "broken", "base"}) {
		t.Fatal("启用失败必须重新协调原配置")
	}
	checkTemplate(t, e)
	value, ok := e.Lookup("shelf")
	if !ok || config(value["config"])["label"] != "base" {
		t.Fatal("读者不能看到半完成的内存视图")
	}
}
