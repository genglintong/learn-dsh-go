package headless

import (
	"bytes"
	"testing"
)

func TestDeep381Stream(t *testing.T) {
	var buf bytes.Buffer
	p := Projection{Diagnostic: &buf}
	delta := func(s string) { p.Stream(Fields{"type": "reasoning-delta", "text": s}) }
	delta("")
	delta("查")
	if buf.String() != "dsh: reasoning:\n查" {
		t.Fatal("必须即时输出")
	}
	p.Stream(Fields{"type": "usage"})
	delta("库存")
	p.Stream(Fields{"type": "block-start", "blockType": "text"})
	delta("第二次\n")
	p.Stream(Fields{"type": "finish"})
	p.JSON = true
	delta("忽略")
	if buf.String() != "dsh: reasoning:\n查库存\ndsh: reasoning:\n第二次\n" {
		t.Fatal("相邻增量只开一次头，机器模式不复制进度")
	}
}
