package learn

import (
	"maps"
	"testing"
)

func Test258Layers(t *testing.T) {
	base := map[string]string{"model": "fast", "effort": "high"}
	home := map[string]string{"model": "small"}
	got := ApplySettings(base, nil, home, nil)
	if !maps.Equal(got, home) {
		t.Fatal("旧强度不应穿过整份替换")
	}
	got["model"] = "changed"
	if home["model"] != "small" || base["model"] != "fast" {
		t.Fatal("改到了输入对象")
	}
	if got := ApplySettings(base, map[string]string{}); got == nil || len(got) != 0 {
		t.Fatal("显式空表要清掉配置")
	}
	if !maps.Equal(ApplySettings(base, nil), base) {
		t.Fatal("缺省应沿用已有配置")
	}
}
