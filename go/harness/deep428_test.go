package harness

import "testing"

func TestDeep428ClassifyOnlyLiveDefinitions(t *testing.T) {
	live, calls := true, 0
	reg, err := NewSDKRegistry("", Tool{
		Definition:      definition("label", "print", nil),
		Current:         func() bool { return live },
		ConcurrencySafe: func(any) bool { calls++; return true },
	})
	if err != nil {
		t.Fatal(err)
	}
	call := ToolCall{Function: ToolFunction{Name: "label", Arguments: "{}"}}
	if !reg.parallel(call) || calls != 1 {
		t.Fatal("the current classifier should accept")
	}
	live = false
	if reg.parallel(call) || calls != 1 {
		t.Fatal("a stale tool must not run its classifier")
	}
	call.Function.Name = "missing"
	if reg.parallel(call) || calls != 1 {
		t.Fatal("an unknown tool must be exclusive")
	}
}
