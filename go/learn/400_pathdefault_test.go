package learn

import "testing"

func Test400SchemaDefault(t *testing.T) {
	for _, tc := range []struct {
		marker map[string]string
		want   string
		ok     bool
	}{
		{map[string]string{"$dshDefault": "cwd"}, "/cart", true},
		{map[string]string{"$dshDefault": "office"}, "/lab/office-kit/outputs", true},
		{map[string]string{"$dshDefault": "cwd", "label": "price"}, "", false},
		{map[string]string{"$dshDefault": "process.env.HOME"}, "", false},
	} {
		v, ok := SchemaDefault(tc.marker, "/lab", "/cart")
		if ok != tc.ok || v != tc.want {
			t.Errorf("无法正确区分位置、业务字段和普通文字，返回 %q %t", v, ok)
		}
	}
}
