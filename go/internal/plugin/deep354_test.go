package plugin

import (
	"strings"
	"testing"
)

func TestDeep354Advice(t *testing.T) {
	cases := []struct {
		r    Change
		hint string
	}{
		{Change{Application: "applied"}, ""},
		{Change{Application: "overridden"}, "higher-priority"},
		{Change{Application: "cancelled"}, "restored"},
		{Change{Application: "restart-required", RestartReason: "no-hmr"}, "only at startup"},
		{Change{Application: "failed", Error: &Fault{"unknown-plugin"}, PackageReceipt: PackageReceipt{PackageResult: &PackageResult{Kind: "disk-full"}}}, "list_plugins"},
		{Change{Application: "failed", Error: &Fault{"operation-error"}, PackageReceipt: PackageReceipt{PackageResult: &PackageResult{Kind: "disk-full"}}}, "disk space"},
	}
	for _, v := range cases {
		got := WithNextStep(v.r)
		same(t, got.Change, v.r)
		if v.hint == "" && got.NextStep != "" || !strings.Contains(got.NextStep, v.hint) {
			t.Fatal("下一步提示应包含", v.hint)
		}
	}
}
