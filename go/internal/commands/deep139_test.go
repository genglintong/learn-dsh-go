package commands

import (
	"testing"
)

func TestDeep139Query(t *testing.T) {
	r := New(map[string]bool{"goal": true, "compact": true, "permission": true, "plan": true, "feedback": true, "export": true})
	for _, line := range []string{"/feedback 42", "/导出", "/permission   ", "/compact 42", "/goals", "/goal\u0085x", "goal"} {
		if _, ok := r.Query("x", line); ok {
			t.Fatal(line)
		}
	}
	for line, want := range map[string]string{" /目标\u3000\u3000a ": "goal \u3000a", "\ufeff/权限\tread ": "permission\tread", " /压缩 ": "compact", "/plan \noff": "plan \noff"} {
		got, ok := r.Query("x", line)
		if !ok || got.Name+got.Args != want {
			t.Fatal(line, got, ok)
		}
	}
	if _, ok := new(Registry).Query("x", "/goal"); ok {
		t.Fatal("disabled")
	}
}
