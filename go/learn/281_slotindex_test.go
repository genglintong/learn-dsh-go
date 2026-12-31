package learn

import (
	"testing"
)

func Test281Index(t *testing.T) {
	for _, k := range []string{"-1", "01", "+1", "1.0", "2", ""} {
		if _, ok := SlotIndex(k, 1, true); ok {
			t.Fatal("拒绝别名和空洞", k)
		}
	}
	if v, ok := SlotIndex("1", 1, true); !ok || v != 1 {
		t.Fatal("直接写入可以追加")
	}
	if _, ok := SlotIndex("1", 1, false); ok {
		t.Fatal("删除和更深的路径不能越界")
	}
	if v, ok := SlotIndex("0", 1, false); !ok || v != 0 {
		t.Fatal("已有位置允许访问")
	}
}
