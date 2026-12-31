package main

import (
	"testing"
)

func controlTreeFixture() (root, child *sdkSession) {
	runtime := &sdkRuntime{childOptions: sdkChildOptions{limit: 1, control: true, query: true, interrupt: true}}
	root = &sdkSession{id: "desk", runtime: runtime}
	child = &sdkSession{id: "p1", runtime: runtime, child: &sdkChild{name: "price", parent: root}, idle: make(chan struct{})}
	root.children.catalog = []*sdkChildEntry{
		{ID: "p1", Name: "price", Label: "check price", Mode: "continuable", live: child},
		{ID: "s1", Name: "stock", Label: "check stock", Mode: "continuable"},
		{ID: "once", Name: "hidden", Mode: "one-shot"},
	}
	root.children.active = 1
	return
}

func TestDeep22LiveAndCold(t *testing.T) {
	root, child := controlTreeFixture()
	want := "Subagent capacity: running=1, limit=1\nlead [inactive] — root agent\nprice [running] — check price\nstock [inactive] — check stock"
	if got := child.listAgents(); got != want {
		t.Fatalf("从子代理也应看到同一棵树，得到 %q", got)
	}
	child.idle = nil
	root.children.active = 0
	root.children.catalog[0].live = nil
	root.idle = make(chan struct{})
	want = "Subagent capacity: running=0, limit=1\nlead [running] — root agent\nprice [inactive] — check price\nstock [inactive] — check stock"
	if got := root.listAgents(); got != want {
		t.Fatalf("应保留目录并归还名额，得到 %q", got)
	}
}

func TestDeep22Dependency(t *testing.T) {
	root, _ := controlTreeFixture()
	root.runtime.childOptions.query = false
	tool := root.controlTools()[0]
	if tool.Definition.Function.Name != "list_agents" || !tool.ConcurrencySafe(nil) {
		t.Fatal("名单查询应为只读工具")
	}
	if out := tool.RunContent(t.Context(), nil); out.Code != "SUBAGENT_CONTROL_QUERY_UNAVAILABLE" {
		t.Fatal("查询服务缺失时不应伪造空名单")
	}
}
