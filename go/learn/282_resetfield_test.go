package learn

import (
	"slices"
	"testing"
)

func Test282Unset(t *testing.T) {
	rows := []string{"绿", "黄"}
	blue := "蓝"
	if !slices.Equal(ResetField(rows, 0, false, &blue), []string{"蓝", "黄"}) {
		t.Fatal("对象键优先回到继承值")
	}
	if !slices.Equal(ResetField(rows, 0, true, &blue), []string{"黄"}) {
		t.Fatal("数组删除整个元素")
	}
	if !slices.Equal(ResetField(rows, 1, false, nil), []string{"绿"}) {
		t.Fatal("未继承的键直接移除")
	}
	if rows[0] != "绿" {
		t.Fatal("删元素不能污染原切片")
	}
}
