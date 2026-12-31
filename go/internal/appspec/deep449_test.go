package appspec

import (
	"errors"
	"testing"
)

func TestDeep449Inspect(t *testing.T) {
	for _, c := range []struct {
		p, m string
		arg  Fields
		want string
	}{
		{"Other", "bad", nil, "INSPECT_PROVIDER_NOT_FOUND"}, {"Runtime", "bad", nil, "INSPECT_METHOD_NOT_FOUND"},
		{"Tool", "listTools", Fields{"extra": true}, "INSPECT_INVALID_INPUT"},
		{"Config", "listConfigs", Fields{"entry": "none"}, "INSPECT_TARGET_NOT_FOUND"},
		{"Event", "listEvents", Fields{"event": "missing"}, "INSPECT_FAILED"},
		{"Config", "listConfigs", Fields{"limit": float64(101)}, "INVALID_ARGS"},
	} {
		_, err := Inspect(Fields{"query": Fields{"platform": "host", "provider": c.p, "method": c.m, "input": c.arg}}, nil, nil)
		var reason *InspectError
		if !errors.As(err, &reason) || string(reason.Code) != c.want {
			t.Fatalf("预期 %s 实际 %v", c.want, err)
		}
	}
	got, err := Inspect(Fields{"query": Fields{"platform": "host", "provider": "Runtime", "method": "getVersion"}}, nil, nil)
	if err != nil || got == nil {
		t.Fatal("坏请求不应损坏目录")
	}
}
