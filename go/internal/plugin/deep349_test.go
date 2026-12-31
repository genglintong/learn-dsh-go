package plugin

import (
	"slices"
	"testing"
)

func TestDeep349Purchase(t *testing.T) {
	q := packageLesson(t, false)
	r := q.run("fruit", InstallOptions{RequestID: "shop"})
	q.check(r, true, "")
	same(t, len(r.Registries), 2)
	same(t, q.installed("unfinished"), "")
	t.Log("第一次写到一半断开，第二次从原清单开始")
	q.expect("installing", "installing", "applying")
	same(t, q.selected("fruit"), true)
	same(t, r.Version, "1.0.0")
	t.Log("新包和启用选择已写入，但当前宿主还没有加载")
	live := func(m *Manager) bool {
		rows, e := m.ListPlugins()
		must(t, e)
		return slices.ContainsFunc(rows, func(r LiveEntry) bool { return r.PatchID == "fruit-row" && r.Enabled })
	}
	same(t, live(q.manager), false)
	next, e := OpenManager(ProfileOptions{Dir: q.dir})
	must(t, e)
	defer next.Close()
	same(t, live(next), true)
	t.Log("按同一清单重新启动，找到了启用的 fruit-row")
}
