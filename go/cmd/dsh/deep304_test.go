package main

import (
	"dsh-lesson/internal/preset"
	"strings"
	"testing"
)

func TestDeep304Guidance(t *testing.T) {
	r := preset.New(preset.Defaults{}, map[string]preset.Module{"stock": {Start: func(preset.Fields, preset.Fields) (preset.Contribution, error) {
		return preset.Contribution{Tools: []string{"subagent", "read", "job_list"}, Sections: []string{"盘点"}}, nil
	}}})
	defer r.Close()
	_, e := r.Register(preset.Definition{ID: "worker", Plugins: []any{preset.Fields{"name": "stock"}}})
	if e != nil {
		t.Fatal(e)
	}
	b, e := r.Mount("worker", "worker")
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	s := &sdkSession{runtime: &sdkRuntime{childOptions: sdkChildOptions{spawn: true, fork: true}}, timeline: &sdkTimeline{binding: b}}
	sections := map[string]string{sdkChildSection: "subagent_fork", "tool:jobs": "任务", "tool:read": "查阅", "tool:write": "写入"}
	s.applyPreset(sections)
	if strings.Contains(sections[sdkChildSection], "subagent_fork") || !strings.Contains(sections[sdkChildSection], "subagent") {
		t.Fatal("只描述开放的委派方式")
	}
	if sections["tool:jobs"] == "" || sections["tool:read"] == "" || sections["tool:write"] != "" || sections[sdkPersonaSection] != "盘点" {
		t.Fatal("分组、工具和角色")
	}
}
