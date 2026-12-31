package projection

import (
	"fmt"
	"testing"
)

// The fixture names are deliberately public. Do not use an actual conversation here.
func TestBasketCheckpoint(t *testing.T) {
	v := lesson(t)
	c := create(t, t.TempDir())
	save(t, c, v)
	printView := func(label string, view *Snapshot) {
		t.Helper()
		if view == nil {
			t.Fatal("没有可见值")
		}
		fmt.Printf("%s　共同进度 %d，标题 %s，金额 %.0f\n", label, view.AsOfSeq, view.Values["title"], view.Values["price"])
	}
	printView("列表", c.View(v.Header))
	snap, e := c.Cold(v.Header, v.Events)
	if e != nil {
		t.Fatal(e)
	}
	expect(t, snap, 3, map[string]any{"title": "checkout", "price": 8.0})
	printView("重放", snap)
	printView("再看列表", c.View(v.Header))
	v.Record.Rows["price"] = Row{2, 1, 99.0}
	save(t, c, v)
	_, matched, e := c.Hydrate(v.Header, v.Events)
	if e != nil {
		t.Fatal(e)
	}
	expect(t, matched, 3, map[string]any{"title": "checkout", "price": 100.0})
	printView("故意写入合法的 99", matched)
	v.Record.Rows["title"] = Row{1, 0, false}
	save(t, c, v)
	_, repaired, e := c.Hydrate(v.Header, v.Events)
	if e != nil {
		t.Fatal(e)
	}
	expect(t, repaired, 3, map[string]any{"title": "checkout", "price": 8.0})
	printView("破坏标题后重算", repaired)
}
