package headless

import (
	"strings"
	"testing"
)

func TestDeep376Policy(t *testing.T) {
	grants := []string{"/A", "/B", "/A"}
	work := RenderPolicy("/cart", "workspace-write", "ask", grants)
	if !strings.Contains(work.Sandbox, `["/A","/B"]`) || !strings.Contains(work.Sandbox, `"/cart"`) || !strings.Contains(work.Approval, "enabled") {
		t.Fatal("显式目录需要按首次出现去重")
	}
	for _, mode := range []string{"read-only", "danger-full-access"} {
		p := RenderPolicy("/cart", mode, "never", grants)
		if !strings.Contains(p.Sandbox, mode) || strings.Contains(p.Sandbox, "/A") || !strings.Contains(p.Approval, "disabled") {
			t.Fatal("把授权目录说错了")
		}
	}
}
