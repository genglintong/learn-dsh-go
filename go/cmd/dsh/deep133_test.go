package main

import (
	"testing"
)

func TestDeep133Readiness(t *testing.T) {
	for _, item := range []struct {
		owned, idle, boot bool
		want              bashReadiness
	}{
		{true, true, true, bashStdinRead}, {false, true, true, bashPending}, {false, false, false, bashPending},
		{false, true, false, bashInferredIdle}, {true, false, false, bashStdinRead}} {
		if got := terminalReadiness(item.owned, item.idle, item.boot); got != item.want {
			t.Fatalf("evidence %+v, decision %v", item, got)
		}
	}
}
