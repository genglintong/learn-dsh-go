package plugin

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"testing"
)

func TestDeep413LiveTail(t *testing.T) {
	streams := packageStreams{activity: make(chan struct{}, 1)}
	streams.out.limit, streams.err.limit, streams.combined.limit = 4, 4, 4
	var terminal bytes.Buffer
	out := streams.sink(&streams.out, &terminal)
	diagnostic := streams.sink(&streams.err, &terminal)
	for _, part := range []struct {
		dst  io.Writer
		text string
	}{{out, "order-123"}, {diagnostic, "XY"}, {out, "4"}} {
		n, e := io.WriteString(part.dst, part.text)
		if n != len(part.text) || e != nil {
			t.Error("转发应报告实际写入的字节数")
		}
	}
	if terminal.String() != "order-123XY4" || string(streams.out.data) != "1234" || string(streams.err.data) != "XY" || string(streams.combined.data) != "3XY4" || !streams.out.truncated {
		t.Error("终端得到全量，两个分流和合流分别保留自己的末尾四字节")
	}
	if len(streams.activity) != 1 {
		t.Error("有待处理的活跃通知时不能阻塞后续读取")
	}
	terminal.Reset()
	var wg sync.WaitGroup
	for _, dst := range []io.Writer{out, diagnostic} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				_, _ = io.WriteString(dst, "响")
			}
		}()
	}
	wg.Wait()
	if terminal.String() != strings.Repeat("响", 200) {
		t.Error("两个并发输出流不能互相覆盖")
	}
	if _, e := io.WriteString(streams.sink(&streams.out, nil), "quiet"); e != nil || string(streams.out.data) != "uiet" {
		t.Error("后台调用无终端时也保留尾部")
	}
}
