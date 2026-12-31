package learn

import (
	"slices"
	"testing"
)

func Test408ManagementPlan(t *testing.T) {
	templates := map[string][]string{"headless": {"base", "headless"}, "empty": {}}
	if v, write := ManagementPlan("headless", true, templates); write || v != nil {
		t.Error("已有清单即使不是默认组合，也不能重新生成")
	}
	v, write := ManagementPlan("headless", false, templates)
	if !write || !slices.Equal(v, []string{"base", "headless"}) {
		t.Fatal("已知模板按原顺序复制")
	}
	v[0] = "bad"
	if templates["headless"][0] != "base" {
		t.Error("新副本不应覆盖下一次使用的模板")
	}
	if v, write := ManagementPlan("shop", false, templates); !write || !slices.Equal(v, []string{"base"}) {
		t.Error("未知配置第一次管理时从 base 开始")
	}
	if v, write := ManagementPlan("empty", false, templates); !write || len(v) != 0 {
		t.Error("空模板也是已知模板")
	}
}
