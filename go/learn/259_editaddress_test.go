package learn

import (
	"slices"
	"testing"
)

func Test259Addresses(t *testing.T) {
	ids := []string{"z", "cost", "", "cost", "a", "cost"}
	got := EditAddresses(ids)
	if !slices.Equal(got, []string{"z", "a"}) {
		t.Fatal("重名不能只保留第一个")
	}
	got[0] = "item"
	if ids[0] != "z" {
		t.Fatal("输入和输出共享了底层数组")
	}
	if len(EditAddresses([]string{"", "p", "p"})) != 0 {
		t.Fatal("没有唯一地址")
	}
}
