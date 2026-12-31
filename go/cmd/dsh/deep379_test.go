package main

import (
	"testing"
)

func TestDeep379Adoption(t *testing.T) {
	log := &sdkTimeline{native: true, origin: "/shop"}
	if validateAdoption("/shop", log, nil) != nil {
		t.Fatal("有效会话")
	}
	for _, bad := range []*sdkTimeline{{origin: "/shop"}, {native: true}, {native: true, origin: "/other"}, {native: true, origin: "/shop", initialPreset: "review"}, {native: true, origin: "/shop", deliveryHeader: map[string]any{"agentPreset": "review"}}} {
		if validateAdoption("/shop", bad, nil) == nil {
			t.Fatal("不应接管")
		}
	}
	if validateAdoption("/shop", log, []sdkEventRow{{Event: sdkEvent{Type: "agent-preset/selected"}}}) == nil {
		t.Error("忽略了历史中的预设")
	}
}
