package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"dsh-lesson/internal/exercise"
)

// The on-ramp must compile without the harness, a network, or a populated
// module cache. Importing the complete learn package here breaks that promise.
func TestDemoNeedsOnlyGo(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "_demo")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module dsh-lesson\n\ngo 1.25\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := exercise.StartDemo("../../learn", dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "06_http.go")); !os.IsNotExist(err) {
		t.Fatal("示范只需要前五章")
	}
	if !testing.Short() {
		bin := filepath.Join(root, "shop.exe")
		build := exec.CommandContext(t.Context(), filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-o", bin, "./_demo/cmd/shop")
		build.Dir = root
		build.Env = append(os.Environ(), "GOENV=off", "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local",
			"GOROOT="+runtime.GOROOT(), "GOMODCACHE="+t.TempDir())
		if output, err := build.CombinedOutput(); err != nil {
			t.Fatalf("示范应能在空模块缓存中构建：%v\n%s", err, output)
		}
		for _, tc := range []struct {
			args []string
			want string
		}{
			{[]string{"3"}, "total:21"}, {[]string{"4"}, "total:28"},
			{[]string{"-status-only", "4"}, "tool_denied"}, {[]string{"0"}, "invalid_arguments"},
		} {
			out, err := exec.CommandContext(t.Context(), bin, tc.args...).Output()
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if err != nil || len(lines) != 6 || !strings.HasSuffix(lines[4], "call-2 "+tc.want) {
				t.Fatalf("参数 %v 的第 4 条消息应回填 %s，错误 %v", tc.args, tc.want, err)
			}
		}
	}
	file := filepath.Join(dir, "05_policy.go")
	if err := os.WriteFile(file, []byte("my experiment"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := exercise.StartDemo("../../learn", dir); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "my experiment" {
		t.Fatal("重复运行不应覆盖读者的试验")
	}
}
