package hmr

import (
	"path/filepath"
	"testing"
)

func TestDeep359Root(t *testing.T) {
	dir := t.TempDir()
	real, e := filepath.EvalSymlinks(dir)
	must(t, e)
	p, e := CanonicalConfig(filepath.Join(dir, "new", "row", "patch"))
	must(t, e)
	same(t, p, filepath.Join(real, "new", "row", "patch"))
	write(t, filepath.Join(dir, "file"), "stock", 3000)
	if _, e = CanonicalConfig(filepath.Join(dir, "file", "patch")); e == nil {
		t.Fatal("父路径已是普通文件")
	}
}
