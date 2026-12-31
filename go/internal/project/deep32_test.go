package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeep32Commit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first bool
	}{{"before-first", true}, {"after-first", false}} {
		t.Run(tc.name, func(t *testing.T) {
			cwd := projectTempDir(t)
			path := filepath.Join(cwd, "price")
			if err := os.WriteFile(path, []byte("one\n"), 0600); err != nil {
				t.Fatal(err)
			}
			observed := &Observations{}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			observed.set(path, info)
			p := newPlan(Access{CWD: cwd}, observed)
			prefix := "*** Add File: first\n+ok\n"
			if tc.first {
				prefix = ""
			}
			ops, err := parsePatch("*** Begin Patch\n" + prefix + "*** Update File: price\n@@\n-one\n+two\n*** Add File: last\n+never\n*** End Patch")
			if err != nil {
				t.Fatal(err)
			}
			batch, errors := p.preflight(t.Context(), ops)
			if len(errors) > 0 {
				t.Fatal(errors)
			}
			if err = os.WriteFile(path, []byte("another editor\n"), 0600); err != nil {
				t.Fatal(err)
			}
			out := p.commit(t.Context(), batch)
			if tc.first {
				if out.Code != "FS_STALE_VERSION" || !strings.Contains(out.Text, "before any change") {
					t.Fatal("首项失败要让调用方收到错误码", out)
				}
			} else {
				if out.Meta["stopped"] != true || out.Code != "" || !strings.Contains(out.Text, "Patch stopped after 1 of 3") || !strings.Contains(out.Text, "Not executed:") {
					t.Fatal("已完成过一项，必须交代实际后果", out)
				}
				first := filepath.Join(cwd, "first")
				if got, err := os.ReadFile(first); err != nil || string(got) != "ok\n" {
					t.Fatal("已完成的第一项不回滚")
				}
				if revision, ok := observed.get(first); !ok || revision == nil {
					t.Fatal("已完成的写入应更新读取记录")
				}
			}
			if _, err = os.Stat(filepath.Join(cwd, "last")); !os.IsNotExist(err) {
				t.Fatal("不能越过失败项继续写")
			}
			if raw, err := os.ReadFile(path); err != nil || string(raw) != "another editor\n" {
				t.Fatal("不能覆盖外部写入")
			}
			if recorded, _ := observed.get(path); !sameVersion(recorded, info) {
				t.Fatal("预检或失败不是一次新的读取")
			}
		})
	}
}
