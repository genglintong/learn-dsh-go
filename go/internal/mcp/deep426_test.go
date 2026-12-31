package mcp

import "testing"

func TestDeep426OnePublication(t *testing.T) {
	wire := &client{}
	one, two := labelListing(wire), labelListing(wire)
	shop := &server{cfg: Config{Loading: "on-demand"}, loaded: map[string]map[string]bool{
		"buyer": {"label": true}, "guest": {},
	}}
	shop.publish(one)
	entry := shop.tool("buyer", one, one.tools["label"])
	other := shop.tool("guest", one, one.tools["label"])
	if entry.Current == nil || other.Current == nil || !entry.Current() || other.Current() {
		t.Fatal("a fresh offer must belong to the right agent")
	}
	shop.publish(two)
	if entry.Current() {
		t.Fatal("same connection, name and schema do not revive the old definition")
	}
	next := shop.tool("buyer", two, two.tools["label"])
	if next.Current == nil || !next.Current() {
		t.Fatal("the surviving name must be offered by the fresh listing")
	}
	shop.publish(nil)
	if next.Current() {
		t.Fatal("a disconnected source cannot execute")
	}
}
