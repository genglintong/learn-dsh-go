package main

import (
	"testing"
)

func TestDeep173Override(t *testing.T) {
	parent := sdkRequestContext{Provider: "one", Model: "base", ContextWindow: 8192}
	leaf := sdkRequestContext{Provider: "one", Model: "unit", ContextWindow: 4096}
	r := &sdkRuntime{requestContext: parent}
	s := sdkSession{runtime: r}
	if s.activeContext() != parent {
		t.Fatal("parent")
	}
	s.child = &sdkChild{flow: &workflowMember{route: leaf}}
	if s.activeContext() != leaf || r.requestContext != parent {
		t.Fatal("local override")
	}
	s.child.flow = nil
	if s.activeContext() != parent {
		t.Fatal("stale")
	}
}
