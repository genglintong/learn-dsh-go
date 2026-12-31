package learn

import (
	"testing"
)

func Test287Conflict(t *testing.T) {
	old, newer := PaperForm{0, 4}, PaperForm{1, 7}
	if got, ok := SaveForm(old, newer, &old.Version, 9); ok || got != newer {
		t.Fatal("不能在锁外凭旧版本覆盖磁盘")
	}
	if got, ok := SaveForm(old, newer, &newer.Version, 9); !ok || got != (PaperForm{2, 9}) {
		t.Fatal("刷新后重试")
	}
	if got, ok := SaveForm(old, newer, nil, 7); !ok || got != newer {
		t.Fatal("相同设置不推进版本")
	}
}
