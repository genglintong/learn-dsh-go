package storage

import (
	"testing"
)

func TestDeep186Update(t *testing.T) {
	s, _ := shop(t)
	d := opened(t, s, basket())
	must(t, d.Put(prices, "A", Value("7")))
	signs := []string{}
	s.Domains.Subscribe(func(c Change) { signs = append(signs, read(t, d, c.Key)) })
	failed := func(v Value) (Value, error) { v[0] = '9'; return v, ErrInvalid }
	if _, e := d.Update(prices, "A", failed); e != ErrInvalid || read(t, d, "A") != "7" || len(signs) > 0 {
		t.Fatal("失败不能改价或发通知", e)
	}
	v, e := d.Update(prices, "A", func(v Value) (Value, error) {
		if string(v) != "7" {
			t.Fatal("基于旧值")
		}
		return Value("8"), nil
	})
	if e != nil || string(v) != "8" || len(signs) != 1 || signs[0] != "8" {
		t.Fatal("提交时序", e, signs)
	}
}
