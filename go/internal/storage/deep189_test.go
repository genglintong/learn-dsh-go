package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeep189BrokenRow(t *testing.T) {
	s, root := shop(t)
	dir := filepath.Join(root, "basket", prices)
	must(t, os.MkdirAll(dir, 0700))
	must(t, os.WriteFile(filepath.Join(dir, "A.json"), []byte(`{"version":2,"record":7}`), 0600))
	must(t, os.WriteFile(filepath.Join(dir, "B.json"), []byte(`{"version":2,"record":false}`), 0600))
	strict := split()
	strict.BackupAndSkip = false
	if _, e := s.Domains.Open(strict); e != ErrInvalid {
		t.Fatal("应先停下", e)
	}
	d := opened(t, s, split())
	if read(t, d, "A") != "7" || read(t, d, "B") != "" {
		t.Fatal("只隔离坏行")
	}
	matches, e := filepath.Glob(filepath.Join(dir, "B.json.bak.*"))
	if e != nil || len(matches) != 1 {
		t.Fatal("找不到备份")
	}
}
