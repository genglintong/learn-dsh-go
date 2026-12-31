package headless

import (
	"bytes"
	"strings"
	"testing"
)

func TestDeep380Filter(t *testing.T) {
	var out bytes.Buffer
	p := Projection{ID: "lead", Out: &out, JSON: true}
	if err := p.Begin("/shop", 3); err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct {
		id, kind string
		seq      int
		publish  bool
	}{
		{"lead", "turn/start", 2, true}, {"other", "turn/start", 3, true}, {"lead", "turn/end", 4, true}, {"lead", "turn/start", 5, true}, {"lead", "tool/result", 6, false}, {"lead", "tool/result", 7, true},
	} {
		if err := p.Observe(e.id, e.seq, e.kind, []byte(`{"turn":2}`), e.publish); err != nil {
			t.Fatal(err)
		}
	}
	if bytes.Count(out.Bytes(), []byte{10}) != 3 || !strings.Contains(out.String(), "turn_start") || strings.Count(out.String(), "tool_result") != 1 {
		t.Fatal("只输出会话头、新回合开始和新增结果")
	}
}
