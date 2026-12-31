package storage

import (
	"testing"
)

func TestDeep192Release(t *testing.T) {
	s, _ := shop(t)
	d := opened(t, s, basket())
	must(t, d.Put(prices, "A", Value("7")))
	must(t, d.Close())
	must(t, d.Close())
	if d.Put(prices, "B", Value("8")) != ErrClosed {
		t.Fatal("关门后仍能写入")
	}
	if _, e := d.Global(); e != ErrClosed {
		t.Fatal("仍可读取旧状态")
	}
	if s.Domains.Get("basket") != nil {
		t.Fatal("未释放名称")
	}
	if read(t, opened(t, s, basket()), "A") != "7" {
		t.Fatal("新句柄没有看到最后的提交")
	}
}
