package learn

import (
	"testing"
)

func Test234Minimum(t *testing.T) {
	current := "v0.2.3-alpha.3"
	for minimum, want := range map[string]string{"": "不支持", "bad": "不支持", "v0.2.3-alpha.2": "允许", "v0.2.3-alpha.10": "请升级", "v0.2.3": "请升级", current: "允许"} {
		if ClientGate(false, current, minimum) != want {
			t.Fatal("不能按字符串顺序比较版本")
		}
	}
	if ClientGate(true, current, "") != "允许" || ClientGate(true, current, "v1.0.0") != "请升级" {
		t.Fatal("内建模型也受新要求约束")
	}
}
