package launcher

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDeep394Swap(t *testing.T) {
	failure := errors.New("publication failed")
	rollback := errors.New("restore failed")
	for _, mode := range []string{"success", "new", "restore", "winner", "keep-backup"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			live, fresh, old := filepath.Join(root, "shop"), filepath.Join(root, "fresh"), filepath.Join(root, "previous")
			makeDir := func(dir, mark string) {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "price"), []byte(mark), 0600); err != nil {
					t.Fatal(err)
				}
			}
			read := func(dir string) string { b, _ := os.ReadFile(filepath.Join(dir, "price")); return string(b) }
			if mode != "new" {
				makeDir(live, "7")
			}
			makeDir(fresh, "12")
			err := commitReplacement(live, fresh, old, func(from, to string) error {
				if from == fresh && mode != "success" && mode != "new" {
					if mode == "winner" {
						makeDir(live, "9")
					}
					return failure
				}
				if from == old && mode == "keep-backup" {
					return rollback
				}
				return os.Rename(from, to)
			})
			if mode == "success" || mode == "new" {
				if err != nil || read(live) != "12" {
					t.Error("新目录没有发布")
				}
				return
			}
			if !errors.Is(err, failure) {
				t.Fatal("发布失败不可被恢复成功掩盖")
			}
			switch mode {
			case "restore":
				if read(live) != "7" || read(old) != "" {
					t.Error("目标空缺时原目录应回位")
				}
			case "winner":
				if read(live) != "9" || read(old) != "7" {
					t.Error("不得覆盖后来写入的目录或删除唯一备份")
				}
			case "keep-backup":
				if !errors.Is(err, rollback) || read(old) != "7" {
					t.Error("双重失败要保留两个原因和原目录")
				}
			}
		})
	}
}
