package harness

import (
	"testing"
)

func TestDeep303Bound(t *testing.T) {
	all, e := NewRegistry("")
	if e != nil {
		t.Fatal(e)
	}
	read := all.Restrict([]string{"catalog_status", "missing", "catalog_status"})
	if len(read.Definitions()) != 1 || read.find("catalog_status") == nil || read.find("catalog_total") != nil {
		t.Fatal("展示与执行要同时收窄")
	}
	if all.find("catalog_total") == nil || len(all.Restrict(nil).Definitions()) != 0 {
		t.Fatal("原表不变且空表拒绝全部")
	}
}
