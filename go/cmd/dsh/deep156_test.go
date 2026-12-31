package main

import (
	"dsh-lesson/internal/ptc"
	"reflect"
	"strings"
	"testing"
)

func TestDeep156Freeze(t *testing.T) {
	inner := map[string]any{"path": "unit.txt"}
	record := ptc.Call{ID: 2, Name: "read", Args: map[string]any{"nested": inner}}
	calls, index, err := programCalls("p", []ptc.Call{record})
	if err != nil || len(calls) != 1 || calls[0].ID != "p:ptc:2" || calls[0].Function.Name != "read" {
		t.Fatal(err, calls)
	}
	inner["path"] = "later"
	value := index[calls[0].ID].Args
	if reflect.DeepEqual(value, record.Args) || !strings.Contains(calls[0].Function.Arguments, "unit.txt") {
		t.Fatal("mutable")
	}
	if _, _, err := programCalls("p", []ptc.Call{record, record}); err == nil {
		t.Fatal("duplicate")
	}
}
