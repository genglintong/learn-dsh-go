package main

import (
	"dsh-lesson/internal/preset"
	"testing"
)

func TestDeep305Recover(t *testing.T) {
	r := preset.New(preset.Defaults{Default: "new"}, nil)
	defer r.Close()
	for _, name := range []string{"new", "store", "gift"} {
		if _, e := r.Register(preset.Definition{ID: name, Plugins: []any{}}); e != nil {
			t.Fatal(e)
		}
	}
	fresh := func() *sdkSession {
		return &sdkSession{runtime: &sdkRuntime{presets: r}, timeline: &sdkTimeline{initialPreset: "store"}}
	}
	s := fresh()
	rows := []sdkEventRow{{Event: sdkEvent{Type: preset.Selected, Data: []byte(`{"agentPreset":"gift"}`)}}}
	if err := s.restorePreset(rows, true); err != nil {
		t.Fatal(err)
	}
	if s.timeline.binding == nil {
		t.Fatal("缺少运行绑定")
	}
	defer s.timeline.binding.Close()
	if s.timeline.initialPreset != "store" || s.timeline.binding.ID() != "gift" {
		t.Fatal("会话头和当前值分开")
	}
	rows[0].Event.Data = []byte("{}")
	if fresh().restorePreset(rows, true) == nil {
		t.Fatal("损坏选择不能自动换成默认")
	}
}
