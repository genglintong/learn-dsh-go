package storage

import (
	"path/filepath"
	"testing"
)

func TestDeep187Version(t *testing.T) {
	s, dir := shop(t)
	path := filepath.Join(dir, "basket.json")
	fixture(t, path)
	spec := basket()
	spec.CompatibleVersions = nil
	if _, e := s.Domains.Open(spec); e != ErrVersion {
		t.Fatal("旧版本没有获准", e)
	}
	d := opened(t, s, basket())
	if read(t, d, "A") != "7" {
		t.Fatal("旧价格丢失")
	}
	if _, e := d.Get("previous", "C"); e != ErrTable {
		t.Fatal("读到了未声明的表")
	}
	must(t, d.Put(prices, "B", Value("9")))
	document(t, path, `{"unit":{"name":"basket","version":2},"global":3,"tables":{"prices":{"A":7,"B":9}}}`)
}
