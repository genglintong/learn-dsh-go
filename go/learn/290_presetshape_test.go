package learn

import (
	"testing"
)

func Test290Shape(t *testing.T) {
	row := PresetRow{Name: "stock"}
	if BrokenPresetRow([]PresetRow{row}) != "" {
		t.Fatal("普通行应通过")
	}
	group := PresetRow{Name: "group", Group: []PresetRow{row, {}}}
	if got := BrokenPresetRow([]PresetRow{row, group, {}}); got != "row 2 row 2" {
		t.Fatal("报告从一开始的第一处错误", got)
	}
}
