package learn

import (
	"slices"
	"testing"
)

func Test369Prepare(t *testing.T) {
	active := []string{"stock", "cart", "stock"}
	changed := map[string]bool{"stock": true, "cart": true, "gone": true}
	if got, ok := StageFactories(active, changed, "gone"); !ok || !slices.Equal(got, []string{"stock", "cart"}) {
		t.Error(got)
	}
	if got, ok := StageFactories(active, changed, "cart"); ok || len(got) > 0 {
		t.Error("未完成准备的批次不可切换")
	}
	if got, ok := StageFactories(active, nil, ""); !ok || len(got) > 0 {
		t.Error(got)
	}
}
