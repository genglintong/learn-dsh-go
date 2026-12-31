package jobs

import (
	"strings"
	"testing"
)

func TestDeep85SizeAndClaim(t *testing.T) {
	makeJob := func() *job {
		j := &job{id: "p7", kind: "bash", status: "completed", detail: "exit code: 0", label: "  price\nmore"}
		j.buffer.push(false, []byte("甲\n"), 1024)
		return j
	}
	full := "background job p7 (bash: price…) finished [status: completed, exit code: 0]. Output:\n甲"
	for _, limit := range []int{0, 2, 4, len(full) - 1, len(full)} {
		j := makeJob()
		got := j.notice(limit)
		if j.inline != (limit == len(full)) || j.inline && got.Text != full || !j.inline && !strings.HasSuffix(got.Text, "Read its output with job_output.") {
			t.Fatalf("上限 %d 时必须按整条通知的字节数选择内容", limit)
		}
		if j.held+j.read() != "甲\n" {
			t.Fatal("写入前必须保留一份可归还的原始输出")
		}
	}
}

func TestDeep85FailedDelivery(t *testing.T) {
	r := New(Default())
	j := &job{id: "p7", background: true, status: "completed", owner: Owner{ID: "desk"}, held: "saved"}
	r.jobs[j.id] = j
	if !strings.HasPrefix(r.Read(t.Context(), "desk", "p7", 0).Text, "saved\n") {
		t.Error("投递失败后没有恢复暂存内容")
	}
	if !strings.HasPrefix(r.Read(t.Context(), "desk", "p7", 0).Text, "(no new output)") {
		t.Error("再次读取不能重放")
	}
}
