package learn

import "testing"

func Test431RootPath(t *testing.T) {
	root := []string{"run_code", "status"}
	inside := []string{"read", "status"}
	for _, ex := range []struct{ name, want string }{{"read", "binding"}, {"status", "direct"}, {"run_code", "direct"}, {"ghost", "unknown"}} {
		if got := RootPath(ex.name, root, inside); got != ex.want {
			t.Fatalf("%s 走到了 %s", ex.name, got)
		}
	}
	if RootPath("read", nil, nil) != "unknown" {
		t.Fatal("空目录没有程序绑定")
	}
}
