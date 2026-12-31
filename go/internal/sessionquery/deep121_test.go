package sessionquery

import (
	"bytes"
	"testing"
)

func TestDeep121ReadOnly(t *testing.T) {
	head := "{\"type\":\"session\",\"version\":4,\"id\":\"a\",\"createdAt\":5,\"isSeeded\":false}\n"
	turn := "{\"type\":\"turn/start\",\"seq\":0,\"time\":7,\"data\":{\"turn\":1}}\n"
	next := "{\"type\":\"step/start\",\"seq\":1,\"time\":9,\"data\":{\"turn\":1,\"step\":1}}\n"
	end := "{\"type\":\"turn/end\",\"seq\":3,\"time\":12,\"data\":{\"turn\":1,\"reason\":{\"kind\":\"completed\"}}}\n"
	prefix := []byte(head + turn + next + "{\"seq\":2")
	copy := bytes.Clone(prefix)
	got, err := parseLog(prefix, false)
	if err != nil || got == nil || got.Err != nil || len(got.Events) != 4 {
		t.Fatal("expected two preserved and two synthetic records", err)
	}
	if integer(got.Events[2]["time"]) != 9 || got.Events[2]["type"] != "step/end" || got.Events[3]["type"] != "turn/end" || !bytes.Equal(prefix, copy) {
		t.Fatal("bad suffix")
	}
	gap, err := parseLog([]byte(head+turn+next+"{\n"+end), false)
	if err == nil && (gap == nil || gap.Err != corrupt) {
		t.Fatal("a complete turn/end crosses the gap")
	}
}
