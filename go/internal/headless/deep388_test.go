package headless

import (
	"bytes"
	"strings"
	"testing"
)

func TestDeep388Exit(t *testing.T) {
	answer := strings.Repeat("货", 12000)
	for _, why := range []string{"completed", "max-tokens", "error"} {
		x := newSampleRun(t)
		x.p.text = answer
		x.p.reason = Fields{"kind": why}
		code, err := x.p.Finish()
		if (code == 0) != (why == "completed") || err != nil || x.last()["text"] != answer || x.last()["type"] != "final" {
			t.Error("终态、答案、退出码必须独立检查")
		}
		if _, err := x.p.Finish(); err == nil {
			t.Error("终态重复")
		}
	}
	var out bytes.Buffer
	p := Projection{Out: &out, text: "七件"}
	if code, e := p.Finish(); code != 1 || e != nil || out.String() != "七件\n" {
		t.Error("缺少停止原因不能算成功")
	}
}
