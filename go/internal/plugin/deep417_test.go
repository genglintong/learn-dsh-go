package plugin

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// This test process is also a small, offline pnpm stand-in. Only an explicit
// sentinel in a temporary profile authorizes it to change the three files.
func TestLessonPackageChild(t *testing.T) {
	i := slices.Index(os.Args, "--")
	if i < 0 || i+2 >= len(os.Args) || os.Args[i+1] != "lesson417" {
		return
	}
	if marker, e := os.ReadFile(".lesson417"); e != nil || string(marker) != "synthetic" {
		t.Fatal("missing fixture")
	}
	args := os.Args[i+2:]
	switch args[0] {
	case "fail":
		os.Exit(23)
	case "add":
		if len(args) != 2 || !filepath.IsAbs(args[1]) {
			t.Fatal("argument must be anchored")
		}
		put(t, "package.json", `{"dependencies":{"stock":"1.0.0"}}`)
		put(t, "pnpm-lock.yaml", "new")
		put(t, filepath.Join("node_modules", "stock", "package.json"), `{"name":"stock","version":"1.0.0","engines":{"dsh":">=14"}}`)
	case "install":
		if len(args) != 2 {
			t.Fatal("repair needs a mode")
		}
		raw, e := os.ReadFile("package.json")
		if e != nil || string(raw) != `{"private":true}` {
			t.Fatal("repair ran before file restore")
		}
		put(t, "repaired", args[1])
		must(t, os.Remove(filepath.Join("node_modules", "stock", "package.json")))
	default:
		t.Fatal("unknown fixture action")
	}
}

func TestDeep417InstallEnd(t *testing.T) {
	binary, e := os.Executable()
	must(t, e)
	opts, e := setupPackageOptions(&PackageOptions{Command: binary, Args: []string{"-test.run=^TestLessonPackageChild$", "--", "lesson417"}})
	must(t, e)
	for _, hasLock := range []bool{true, false} {
		dir, e := filepath.EvalSymlinks(t.TempDir())
		must(t, e)
		m := Manager{opts: ProfileOptions{Dir: dir, Packages: opts, Host: Platform()}, packages: newPackageState()}
		t.Cleanup(m.packages.stop)
		put(t, m.userFile(".lesson417"), "synthetic")
		put(t, m.userFile("package.json"), `{"private":true}`)
		if hasLock {
			put(t, m.userFile(pnpmLock), "old")
		}
		var out, diag bytes.Buffer
		args := []string{"add", "./stock.tgz"}
		code, e := m.forwardCLI(t.Context(), dir, args, &out, &diag)
		if code != 1 || !errors.Is(e, ErrIncompatible) || !strings.Contains(diag.String(), "restored") {
			t.Fatalf("安装后查出冲突，恢复后仍须返回失败，实际状态 %d", code)
		}
		if args[1] != "./stock.tgz" {
			t.Error("调用方参数被改动")
		}
		manifest, err := os.ReadFile(m.userFile("package.json"))
		if err != nil || string(manifest) != `{"private":true}` {
			t.Fatal("重装结束时要再确认原清单仍在")
		}
		mode, err := os.ReadFile(m.userFile("repaired"))
		if err != nil {
			t.Fatal("没有重装还原后的依赖")
		}
		lock, err := os.ReadFile(m.userFile(pnpmLock))
		if hasLock && (err != nil || string(lock) != "old" || string(mode) != "--frozen-lockfile") || !hasLock && (!os.IsNotExist(err) || string(mode) != "--config.lockfile=false") {
			t.Fatal("恢复模式必须取决于旧锁文件是否存在")
		}
		if _, e := os.Stat(m.userFile(filepath.Join("node_modules", "stock", "package.json"))); !os.IsNotExist(e) {
			t.Fatal("不兼容包仍在安装树里")
		}
		t.Logf("原先有锁 %t → 重装 %s → 清单已还原，锁存在 %t，移除不兼容的 stock，退出 %d", hasLock, mode, err == nil, code)
		code, e = m.forwardCLI(t.Context(), dir, []string{"fail"}, &out, &diag)
		if code != 23 || e != nil {
			t.Error("外部进程失败要保留原码")
		}
	}
}
