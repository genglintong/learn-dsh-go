package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeep191Rollback(t *testing.T) {
	s, dir := shop(t)
	d := opened(t, s, split())
	for _, k := range []string{"A", "B"} {
		must(t, d.Put(prices, k, Value("7")))
	}
	folder := filepath.Join(dir, "basket", prices)
	bad := filepath.Join(folder, "B.json.deleting")
	must(t, os.Mkdir(bad, 0700))
	if n, e := d.DeleteMany(prices, []string{"A", "B"}); e == nil || n != 0 {
		t.Fatal("第二项失败后仍然提交")
	}
	document(t, filepath.Join(folder, "A.json"), `{"version":2,"record":7}`)
	must(t, os.Remove(bad))
	n, e := d.DeleteMany(prices, []string{"A", "B"})
	if n != 2 || e != nil {
		t.Fatal("无法重试", e)
	}
	if files, e := os.ReadDir(folder); e != nil || len(files) != 0 {
		t.Fatal("暂存名仍在目录中")
	}
}
