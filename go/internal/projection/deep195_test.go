package projection

import (
	"testing"
)

func TestDeep195Price(t *testing.T) {
	rows := lesson(t).Record.Rows
	r := units()
	expect(t, r.View(rows), 0, map[string]any{"title": "basket", "price": 7.0})
	expect(t, r.View(rows, "price"), 1, map[string]any{"price": 7.0})
	rows["price"] = Row{Version: 1, Value: 99.0}
	if r.View(rows, "hidden", "price") != nil {
		t.Fatal("旧版本与私有单元均不可见")
	}
	rows["title"] = Row{Version: 1, Value: 3}
	if r.View(rows) != nil {
		t.Fatal("标题不是字符串")
	}
}
