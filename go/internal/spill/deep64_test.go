package spill

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDeep64OwnedExpiry(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, Bucket("course"))
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	cutoff := time.Unix(1700000000, 0)
	const prefix = "112233445566-"
	for name, offset := range map[string]int{prefix + "old": -2, prefix + "boundary": 0, prefix + "new": 1, "notes": -4} {
		file := filepath.Join(path, name)
		if err := os.WriteFile(file, []byte("ok"), 0600); err != nil {
			t.Fatal(err)
		}
		when := cutoff.Add(time.Duration(offset) * time.Second)
		if err := os.Chtimes(file, when, when); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("notes", filepath.Join(path, prefix+"link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(path, prefix+"dir"), 0700); err != nil {
		t.Fatal(err)
	}
	sweep(root, cutoff)
	sweep(root, cutoff)
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	t.Logf("清理两次，留下 %q", got)
	if !slices.Equal(got, []string{prefix + "boundary", prefix + "dir", prefix + "link", prefix + "new", "notes"}) {
		t.Error("只能处理严格早于阈值的受管普通文件")
	}
}
