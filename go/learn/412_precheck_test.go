package learn

import (
	"slices"
	"testing"
)

func Test412FirstDenial(t *testing.T) {
	var calls []string
	lookup := func(name string) PreflightResult {
		calls = append(calls, name)
		return map[string]PreflightResult{"tea": {true, false, false}, "stock": {true, true, true}, "old": {true, true, false}}[name]
	}
	denied, stop := FirstDenial([]string{"unknown", "stock", "old", "tea"}, lookup)
	if !stop || denied != "old" || !slices.Equal(calls, []string{"unknown", "stock", "old"}) {
		t.Error("只在未豁免的已知冲突处提前停止")
	}
	if name, stop := FirstDenial([]string{"unknown", "stock", "tea"}, lookup); stop || name != "" {
		t.Error("没有提前拒绝的证据，仍需走安装后检查")
	}
}
