package learn

import (
	"testing"
)

func Test297Lease(t *testing.T) {
	for _, v := range [][2]bool{{false, false}, {true, true}} {
		if n, ok := PinPreset(3, v[0], v[1]); ok || n != 3 {
			t.Fatal("不可用时不得新增持有者")
		}
	}
	if n, ok := PinPreset(3, true, false); !ok || n != 4 {
		t.Fatal("可用版本应多一份租约")
	}
}
