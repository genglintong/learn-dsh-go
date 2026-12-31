package plugin

import (
	"testing"
)

func TestDeep356Lifecycle(t *testing.T) {
	f := liveDemo(t, "Toggle")
	f.clean()
	if f.toggle(false).Application != "applied" || f.manager.ModuleActive("./plugin.mjs") {
		t.Fatal("禁用仍在等待重启")
	}
	put(t, f.entry, "version-2")
	f.clean()
	f.expect("start1", "stop1")
	if f.toggle(true).Application != "applied" || !f.manager.ModuleActive("./plugin.mjs") {
		t.Fatal("未加载当前文件")
	}
	f.clean()
	f.expect("start1", "stop1", "start2")
}
