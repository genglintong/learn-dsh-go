package storage

import (
	"testing"
)

func TestDeep190Batch(t *testing.T) {
	s, _ := shop(t)
	d := opened(t, s, split())
	for _, k := range []string{"A", "B"} {
		must(t, d.Put(prices, k, Value("7")))
	}
	seen := ""
	s.Domains.Subscribe(func(c Change) {
		if n, e := d.Size(prices); e != nil || n != 0 {
			t.Error("观察者看到了半批结果")
		}
		seen += c.Key
	})
	n, e := d.DeleteMany(prices, []string{"B", "X", "B", "A"})
	if e != nil || n != 2 || seen != "BA" {
		t.Fatal(n, e, seen)
	}
	n, e = d.DeleteMany(prices, []string{"B"})
	if n != 0 || e != nil || seen != "BA" {
		t.Fatal("重复发送")
	}
}
