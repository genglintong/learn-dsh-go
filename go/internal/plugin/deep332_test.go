package plugin

import (
	"testing"
)

func TestDeep332Select(t *testing.T) {
	q := demoManager(t)
	m := q.manager
	_, e := m.selectBundle("extra", false)
	must(t, e)
	s, e := m.manifest()
	must(t, e)
	same(t, s.selected, []string{"core"})
	for range 2 {
		ids, e := m.selectBundle("extra", true)
		must(t, e)
		same(t, ids, []string{"managed"})
	}
	s, e = m.manifest()
	must(t, e)
	same(t, s.selected, []string{"core", "extra"})
	if _, e = m.selectBundle("core", false); e == nil {
		t.Fatal("不可移除管理器")
	}
}
