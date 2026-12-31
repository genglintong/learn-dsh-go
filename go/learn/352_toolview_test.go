package learn

import (
	"slices"
	"testing"
)

func Test352Projection(t *testing.T) {
	keys := []string{"name", "meta", "listedByDefault", "update", "rows"}
	if !slices.Equal(VisiblePluginKeys(keys, true), []string{"name", "rows"}) {
		t.Fatal("管理字段进入了模型清单")
	}
	if !slices.Equal(VisiblePluginKeys([]string{"rowId", "meta"}, false), []string{"rowId"}) {
		t.Fatal("检查每个声明行")
	}
	if keys[1] != "meta" {
		t.Fatal("不能改写原始清单")
	}
}
