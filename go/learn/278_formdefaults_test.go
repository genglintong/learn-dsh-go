package learn

import (
	"testing"
)

func Test278Defaults(t *testing.T) {
	label := "蓝色"
	leaf := FormDefault{Hidden: true, Live: true, Required: true, Default: &label}
	got := PublicDefaults(FormDefault{Live: true, Default: &label, Children: []FormDefault{leaf}})
	if got.Live || got.Default == nil || *got.Default != label || len(got.Children) != 1 {
		t.Fatal("保留展示默认值")
	}
	v := got.Children[0]
	if v.Live || v.Required || v.Default != nil {
		t.Fatal("只写控件不应带出默认值和必填提示")
	}
	if leaf.Default == nil || !leaf.Required {
		t.Fatal("原规则仍要用于验证")
	}
}
