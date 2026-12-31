package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDeep185Open(t *testing.T) {
	s, root := shop(t)
	path := filepath.Join(root, "basket.json")
	must(t, os.WriteFile(path, []byte("{"), 0600))
	if _, e := s.Domains.Open(basket()); !errors.Is(e, ErrMalformed) {
		t.Fatal("损坏的整表应在打开时报告", e)
	}
	if s.Domains.Get("basket") != nil {
		t.Fatal("失败的句柄被发布")
	}
	fixture(t, path)
	d := opened(t, s, basket())
	if _, e := s.Domains.Open(basket()); !errors.Is(e, ErrAlreadyOpen) {
		t.Fatal("重复占名", e)
	}
	if read(t, d, "A") != "7" {
		t.Fatal("没有加载旧表")
	}
	must(t, d.Close())
	opened(t, s, basket())
}
