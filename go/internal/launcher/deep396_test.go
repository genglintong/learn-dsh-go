package launcher

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dsh-lesson/internal/profile"
)

func TestDeep396OverlayPaths(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "profiles", "shop")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	local, global := filepath.Join(dir, profile.PatchFile), filepath.Join(home, profile.PatchFile)
	for _, p := range []string{global, local} {
		if e := os.WriteFile(p, []byte("[]"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	first, _ := filepath.Abs("retail.yml")
	last := filepath.Join(home, "final.yml")
	args := []string{"retail.yml", last, "retail.yml"}
	got, err := OverlayPaths(dir, home, args, false)
	if err != nil || !slices.Equal(got, []string{local, global, first, last, first}) {
		t.Fatal("先局部再全局，显式路径必须保序且保留重放")
	}
	if e := os.Remove(global); e != nil {
		t.Fatal(e)
	}
	got, err = OverlayPaths(dir, home, nil, false)
	if err != nil || !slices.Equal(got, []string{local}) {
		t.Error("全局层可省略")
	}
	if e := os.Mkdir(global, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := OverlayPaths(dir, home, nil, false); e == nil {
		t.Error("存在但类型不对时应失败")
	}
	if p, e := OverlayPaths(dir, home, nil, true); e != nil || len(p) != 0 {
		t.Error("默认导出应在探测本地文件前返回")
	}
}
