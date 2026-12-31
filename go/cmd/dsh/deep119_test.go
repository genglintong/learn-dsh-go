package main

import (
	"encoding/json"
	"testing"
)

func TestDeep119ForkOwner(t *testing.T) {
	row := func(kind, body string) sdkEventRow {
		return sdkEventRow{Event: sdkEvent{Type: kind, Data: json.RawMessage(body)}}
	}
	id := row("subagent/descriptor", "{}")
	inherit := row("session/end-seed", `{"inherited":true}`)
	resume := row("session/end-seed", "{}")
	end := row("turn/end", "{}")
	for _, tc := range []struct {
		rows []sdkEventRow
		want int
	}{
		{[]sdkEventRow{id}, 0}, {[]sdkEventRow{id, end, inherit, id}, 3}, {[]sdkEventRow{end, inherit, id}, 2},
		{[]sdkEventRow{id, id}, -1}, {[]sdkEventRow{id, end, resume, id}, -1}, {[]sdkEventRow{inherit, id}, -1}, {[]sdkEventRow{end}, -1},
	} {
		if got := descriptorPosition(tc.rows); got != tc.want {
			t.Fatalf("当前身份位置 %d，预期 %d", got, tc.want)
		}
	}
}
