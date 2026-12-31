package learn

import (
	"testing"
)

func Test364Safety(t *testing.T) {
	if ReplacementReason(true, []string{""}) != "host-module" {
		t.Error("宿主优先")
	}
	if ReplacementReason(false, []string{"a", ""}) != "unmanaged-plugin" {
		t.Error("漏掉未托管实例")
	}
	if ReplacementReason(false, []string{"a", "a"}) != "" || ReplacementReason(false, nil) != "" {
		t.Error("可替换")
	}
}
