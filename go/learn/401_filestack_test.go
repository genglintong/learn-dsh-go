package learn

import (
	"slices"
	"testing"
)

func Test401WalkFiles(t *testing.T) {
	tree := map[string][]string{"shop": {"east", "west"}, "east": {"price"}, "west": {"price"}, "price": nil}
	seen, ok := WalkFiles(tree, "shop")
	if !ok || !slices.Equal(seen, []string{"shop", "east", "price", "west", "price"}) {
		t.Error("第二个分支可以再次引用同一份价格")
	}
	tree["east"] = []string{"shop"}
	seen, ok = WalkFiles(tree, "shop")
	if ok || !slices.Equal(seen, []string{"shop", "east", "west", "price"}) {
		t.Error("遇到环只停当前分支")
	}
	delete(tree, "east")
	seen, ok = WalkFiles(tree, "shop")
	if ok || !slices.Equal(seen, []string{"shop", "west", "price"}) {
		t.Error("缺文件和存在但没有子节点不同")
	}
}
