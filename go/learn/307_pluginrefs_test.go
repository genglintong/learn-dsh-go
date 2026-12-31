package learn

import (
	"testing"
)

func Test307First(t *testing.T) {
	words := []PluginWord{{"system", "box", "引导"}, {"user", "box", "苹果"}, {"user", "stock", "库存"}, {"user", "box", "别名"}}
	got := FirstMentions(words)
	if len(got) != 2 || got[0].Label != "苹果" || got[1].Name != "stock" {
		t.Fatal("用户首次有效引用优先")
	}
}
