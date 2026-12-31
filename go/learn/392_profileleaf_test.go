package learn

import "testing"

func Test392ProfileLeaf(t *testing.T) {
	for _, name := range []string{"", "..", ".", "../shop", "a/../shop", "a\\b", "NODE_MODULES", "DeskTop", "a\nb"} {
		if ProfileLeaf(name) {
			t.Error("拒绝保留名和路径，不应在清理路径后再取末段")
		}
	}
	for _, name := range []string{"shop", "报价", "shop.v2", "headless"} {
		if !ProfileLeaf(name) {
			t.Errorf("单段名字 %q 可以选择", name)
		}
	}
}
