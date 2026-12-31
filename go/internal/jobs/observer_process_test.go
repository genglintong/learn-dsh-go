//go:build unix

package jobs

import (
	"strings"
	"testing"
	"time"
)

// Exercise both pipe pumps against a real temporary process. The first
// viewer must not steal the model's owning read.
func TestJobObservationDemo(t *testing.T) {
	cfg := Default()
	cfg.Controls = true
	r := New(cfg)
	defer r.Close()
	owner := Owner{ID: "desk", Scopes: []string{"lesson", "workshop"}}
	observed := make(chan struct{}, 1)
	defer r.Subscribe(Filter{Scope: "lesson"}, func(e JobEvent) {
		if e.Type == "settled" {
			observed <- struct{}{}
		}
	})()
	defer r.Subscribe(Filter{Scope: "elsewhere"}, func(e JobEvent) { t.Errorf("wrong scope %s", e.Type) })()
	defer r.Subscribe(Filter{All: true}, func(e JobEvent) {
		if e.Type == "registered" {
			panic("broken view")
		}
	})()
	cmd := Command{Owner: owner, ID: "once", Kind: "bash", Label: "quote", Background: true,
		Program: "/bin/sh", Cwd: t.TempDir(), Env: []string{"PATH=/usr/bin:/bin"},
		Args: []string{"-c", "printf '价7';printf 'Q' >&2"}}
	started := r.Run(t.Context(), cmd)
	id := strings.TrimPrefix(started.Text, "started background job ")
	if started.Code != "" || id == started.Text {
		t.Fatal("start", started.Code)
	}
	select {
	case <-observed:
	case <-time.After(3 * time.Second):
		t.Fatal("missing settlement")
	}
	if len(r.Snapshots("desk")) != 1 || len(r.Snapshots("other")) != 0 {
		t.Fatal("visibility")
	}
	for i := 1; i <= 2; i++ {
		data, err := r.ReadAt("desk", id, 0)
		if err != nil || data.Next != 5 || data.Lossy {
			t.Fatal(err, data)
		}
		byChannel := map[string]string{}
		for _, c := range data.Chunks {
			byChannel[c.Channel] += c.Text
		}
		if byChannel["stdout"] != "价7" || byChannel["stderr"] != "Q" {
			t.Fatal(byChannel)
		}
		t.Logf("观察者 %d 从零读到 %d 字节，标准输出 %q，错误通道 %q", i, data.Next, byChannel["stdout"], byChannel["stderr"])
	}
	one := r.Read(t.Context(), "desk", id, 0)
	if one.Code != "" || !strings.Contains(one.Text, "价7") || !strings.Contains(one.Text, "[stderr]\nQ") {
		t.Fatal(one.Code)
	}
	two := r.Read(t.Context(), "desk", id, 0)
	if !strings.HasPrefix(two.Text, "(no new output)") {
		t.Fatal("repeated read")
	}
	t.Log("模型第一次读到两路输出，第二次只读到状态。")
}
