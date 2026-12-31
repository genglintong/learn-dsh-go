package projection

import (
	"testing"
)

func TestDeep199Repair(t *testing.T) {
	v := lesson(t)
	c := create(t, t.TempDir())
	v.Record.Rows["price"] = Row{2, 1, 99.0}
	save(t, c, v)
	_, snap, err := c.Hydrate(v.Header, v.Events)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, snap, 3, map[string]any{"price": 100.0, "title": "checkout"})
	v.Record.Rows["title"] = Row{1, 0, false}
	save(t, c, v)
	_, snap, err = c.Hydrate(v.Header, v.Events)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, snap, 3, map[string]any{"price": 8.0, "title": "checkout"})
	if _, _, err = c.Hydrate(v.Header, v.Events[1:]); err != ErrGap {
		t.Fatal("全量日志也坏了就要返回错误")
	}
}
