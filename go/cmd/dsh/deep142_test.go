package main

import (
	"testing"
)

func TestDeep142Reply(t *testing.T) {
	for _, host := range []bool{true, false} {
		for _, native := range []bool{true, false} {
			for _, seq := range []int{0, 8} {
				outcome := sdkCommandOutcome{Kind: "success", Text: "done", SourceSeq: seq}
				value := commandResponse(host, native, "demo", outcome)
				if !host {
					if value["kind"] != "command" {
						t.Fatal(value)
					}
					value, _ = value["execution"].(map[string]any)
				}
				want := outcome
				if native && seq > 0 {
					want.SourceSeq--
				}
				if value["commandId"] != "demo" || value["result"] != want || len(value) != 2 {
					t.Fatal(value, want)
				}
			}
		}
	}
}
