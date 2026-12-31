package mcp

import "testing"

func TestDeep427DropOnlyAbsentNames(t *testing.T) {
	shop := &server{loaded: map[string]map[string]bool{
		"buyer": {"lookup": true, "label": true}, "auditor": {"lookup": true},
	}}
	shop.publish(nil)
	if shop.active != nil || !shop.loaded["buyer"]["lookup"] {
		t.Fatal("disconnect must preserve the earlier selection")
	}
	next := labelListing(&client{})
	shop.publish(next)
	if shop.snapshot() != next || !shop.loaded["buyer"]["label"] || shop.loaded["auditor"]["label"] {
		t.Fatal("each agent keeps just its surviving selection")
	}
	next = labelListing(&client{})
	next.tools["lookup"] = remoteTool{raw: "lookup"}
	shop.publish(next)
	for agent, names := range shop.loaded {
		if names["lookup"] {
			t.Fatalf("%s silently regained a tool after an intervening withdrawal", agent)
		}
	}
	shop.publish(&generation{tools: map[string]remoteTool{}})
	if len(shop.loaded["buyer"]) != 0 {
		t.Fatal("a published empty listing must retire all names")
	}
}
