package main

import (
	"reflect"
	"testing"
)

func TestDeep39WinningRank(t *testing.T) {
	var merged sdkHookMerge
	for _, out := range []sdkHookOutput{
		{decision: "ask", reason: "operator", additionalContext: "a"},
		{decision: "block", reason: "lint", additionalContext: "b"},
		{decision: "allow", reason: "weaker"},
		{decision: "deny", reason: "policy"},
		{decision: "ask", reason: "old", additionalContext: "c"},
	} {
		merged.add(out)
	}
	want := sdkHookDecision{rank: 2, reason: "lint\n\npolicy", hints: []string{"a", "b", "c"}}
	if got := merged.result(); !reflect.DeepEqual(got, want) {
		t.Fatalf("最严结论、同级原因与全部提示应分别计算，得到 %+v", got)
	}
}
