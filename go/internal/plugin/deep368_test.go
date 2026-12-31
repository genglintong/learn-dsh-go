package plugin

import (
	"testing"
)

func TestDeep368InputStamp(t *testing.T) {
	f := liveDemo(t, "Toggle")
	tick := func() (Generation, error) { return f.manager.refreshProfile(t.Context(), true, nil) }
	put(t, f.entry, "version-2")
	r, e := tick()
	must(t, e)
	if r.Live != nil {
		t.Fatal("配置没变，自动通知应跳过")
	}
	f.expect("start1")
	f.clean()
	f.expect("start1", "stop1", "start2")
	put(t, f.path, `[{"insert":[{"id":"other","name":"./absent.mjs"}]}]`)
	if _, e = tick(); e == nil {
		t.Fatal("首次启动失败没有上报")
	}
	r, e = tick()
	must(t, e)
	same(t, len(r.Warnings), 1)
	r, e = tick()
	must(t, e)
	if r.Live != nil {
		t.Fatal("成功后的重复通知不应重试")
	}
}
