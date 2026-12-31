package mcp

import (
	"testing"
)

func TestDeep93LoadIsAllOrNothing(t *testing.T) {
	offered := map[string]remoteTool{"a": {public: "A"}, "b": {public: "B"}}
	old := map[string]bool{"b": true}
	fail := load("shop", offered, old, []string{"a", "missing"})
	if !fail.IsError || old["a"] || !old["b"] {
		t.Fatal("invalid group changed the live tool set")
	}
	result := load("shop", offered, old, []string{"b", "a", "a"})
	if result.Text != "Loaded: A.\nAlready loaded: B." || !old["a"] || !old["b"] {
		t.Fatal("registration or duplicate handling")
	}
	if load("shop", offered, old, nil).IsError != true {
		t.Fatal("empty request silently accepted")
	}
}
