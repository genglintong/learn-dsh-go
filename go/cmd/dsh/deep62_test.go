package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Resolve a trusted host program before entering the isolated workspace.
// npm ci installs one platform-specific package in a clean checkout.
func searchTestProgram(t *testing.T) string {
	t.Helper()
	if path := os.Getenv("DSH_RG_PATH"); filepath.IsAbs(path) {
		return path
	}
	for _, file := range []string{"rg", "rg.exe"} {
		files, err := filepath.Glob("../../../node_modules/@vscode/ripgrep-*/bin/" + file)
		if err == nil && len(files) == 1 {
			if path, err := filepath.Abs(files[0]); err == nil {
				return path
			}
		}
	}
	if path, err := exec.LookPath("rg"); err == nil && filepath.IsAbs(path) {
		return path
	}
	t.Fatal("请在项目根目录运行 npm ci，或把 DSH_RG_PATH 指向本机 rg 的绝对路径")
	return ""
}

func TestDeep62LocateBeforeEditing(t *testing.T) {
	cwd, home := t.TempDir(), t.TempDir()
	const path = "lib/price.go"
	dest := filepath.Join(cwd, path)
	if err := os.Mkdir(filepath.Dir(dest), 0700); err != nil {
		t.Fatal(err)
	}
	const old = "package lib\nfunc Total(q int) int {\n return q + 7\n}\n"
	if err := os.WriteFile(dest, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "other.go"), []byte("package other\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var request atomic.Int32
	model := func(_ context.Context, in scriptInput) scriptBlock {
		n := request.Add(1)
		check := func(id string, bad bool, part string) {
			r, ok := in.result(id)
			if !ok || r.IsError != bad || len(r.Content) == 0 || !strings.Contains(filepath.ToSlash(r.Content[0].Text), part) {
				t.Errorf("请求 %d 缺少 %s 的预期回执", n, id)
			}
		}
		edit := func(id string) scriptBlock {
			return scriptCall(id, "edit", map[string]any{"file_path": path, "old_string": "q + 7", "new_string": "q * 7"})
		}
		switch n {
		case 1:
			t.Log("1 还不知道路径，先列 *.go")
			return scriptCall("paths", "glob", map[string]any{"pattern": "*.go"})
		case 2:
			check("paths", false, path)
			check("paths", false, "other.go")
			t.Log("2 两个候选文件，按函数名定位")
			return scriptCall("find", "grep", map[string]any{"pattern": "func Total", "include": "*.go"})
		case 3:
			check("find", false, "lib/price.go\nLine 2: func Total")
			t.Log("3 搜到了目标，尝试盲改")
			return edit("blind")
		case 4:
			check("blind", true, "read")
			if data, err := os.ReadFile(dest); err != nil || string(data) != old {
				t.Error("未读就修改了文件")
			}
			t.Log("4 盲改被拒，磁盘未变。显式 read")
			return scriptCall("observe", "read", map[string]any{"file_path": path})
		case 5:
			check("observe", false, "q + 7")
			t.Log("5 有当前版本的读记录，再试完全相同的编辑")
			return edit("fix")
		case 6:
			check("fix", false, "updated")
			t.Log("6 收到成功回执，在进程外核对完整文件")
		default:
			t.Error("模型调用次数超出预期")
		}
		return scriptAnswer("done")
	}
	runIsolatedSDK(t, cwd, home, "search", model, func(s localScenario) { s.ask("fix Total") })
	if request.Load() != 6 {
		t.Errorf("请求数 = %d", request.Load())
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != strings.Replace(old, "q + 7", "q * 7", 1) {
		t.Fatal("磁盘文件与编辑不符")
	}
}
