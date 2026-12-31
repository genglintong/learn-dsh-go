package learn

import (
	"testing"
)

func Test284Check(t *testing.T) {
	old := ShopSetting{"苹果", 4}
	valid := ShopSetting{"纸盒", 20}
	if got, ok := CheckSetting(old, []ShopSetting{valid, {"纸盒", 21}}); ok || got != old {
		t.Fatal("最后一步非法，全批保留原值")
	}
	if got, ok := CheckSetting(old, []ShopSetting{{}, valid}); !ok || got != valid {
		t.Fatal("先构造候选，再校验最终值")
	}
	if _, ok := CheckSetting(old, []ShopSetting{{"", 7}}); ok {
		t.Fatal("检查必填名称")
	}
}
