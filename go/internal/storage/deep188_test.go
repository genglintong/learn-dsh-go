package storage

import (
	"path/filepath"
	"testing"
)

func TestDeep188Directory(t *testing.T) {
	s, dir := shop(t)
	fixture(t, filepath.Join(dir, "basket.json"))
	d := opened(t, s, split())
	if read(t, d, "B") != "8" {
		t.Fatal("没有迁移旧表")
	}
	g, e := d.Global()
	must(t, e)
	if string(g) != "1" {
		t.Fatal("全局槽应取初始值")
	}
	if n, e := d.DeleteMany(prices, []string{"A", "B"}); n != 2 || e != nil {
		t.Fatal(n, e)
	}
	must(t, d.Close())
	if n, e := opened(t, s, split()).Size(prices); n != 0 || e != nil {
		t.Fatal("空表被旧文件填回", n, e)
	}
}
