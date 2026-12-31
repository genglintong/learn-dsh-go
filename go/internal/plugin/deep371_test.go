package plugin

import (
	"context"
	"testing"
)

func TestDeep371RestoreFailure(t *testing.T) {
	f := sourceDemo(t, "Batch")
	h := f.manager.hot
	id := h.order[0]
	old := h.active[id]
	old.start = func(context.Context, Fields) (Stop, error) { return nil, ErrUnavailable }
	h.active[id] = old
	put(t, f.price, "activate")
	f.changeFile("2", true, f.entry, f.price)
	f.expect("start1", "starta", "stop1", "start2", "stopa", "stop2", "starta")
	if f.manager.ModuleActive("./plugin.mjs") || !f.manager.ModuleActive("./second.mjs") {
		t.Fatal("恢复失败时须保留真实运行状态")
	}
	same(t, len(h.order), 1)
	put(t, f.price, "b")
	f.clean()
	if !f.manager.ModuleActive("./plugin.mjs") {
		t.Fatal("配置重试没有启动缺失的实例")
	}
}
