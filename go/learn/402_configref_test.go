package learn

import (
	"slices"
	"testing"
)

func Test402ConfigRefs(t *testing.T) {
	catalog := map[string]bool{"quote": true, "tax": true, "agent": false}
	got, ok := ConfigRefs([]string{"tax", "agent", "quote", "tax"}, catalog)
	if !ok || !slices.Equal(got, []string{"config0", "unknownConfig", "config1", "config0"}) {
		t.Error("声明复用，已知没有 Config 不影响完整性")
	}
	got, ok = ConfigRefs([]string{"new", "quote"}, catalog)
	if ok || !slices.Equal(got, []string{"unknownConfig", "config0"}) {
		t.Error("未知插件保留位置，下一项仍能得到本次调用的第一号定义")
	}
}
