package profile

import (
	"strings"
	"testing"
)

func TestDeep325Fallback(t *testing.T) {
	base := []Row{{"insert": []any{Row{"id": "price", "name": "stock"}}}}
	start := []byte("# fruit\n- id: price\n  disabled: true\n")
	out, changed, e := SwitchPatch(start, base, "price", "stock", true)
	if e != nil || !changed || !strings.Contains(string(out), "fruit") {
		t.Fatal("没有保留说明")
	}
	list, e := PatchRows(out)
	if e != nil || len(list) != 0 {
		t.Fatal("不再需要单一开关")
	}
	raw := []byte("- id: price\n  disabled: true\n  config: { amount: 3 }\n")
	out, changed, e = SwitchPatch(raw, base, "price", "stock", true)
	if e != nil || !changed {
		t.Fatal("改字段失败")
	}
	list, e = PatchRows(out)
	if e != nil || len(list) != 1 || list[0]["disabled"] != false || list[0]["config"] == nil {
		t.Fatal("保留独立参数")
	}
	again, changed, e := SwitchPatch(out, base, "price", "stock", true)
	if e != nil || changed || string(again) != string(out) {
		t.Fatal("无变化不应重写文件")
	}
}
