package project

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"dsh-lesson/harness"
)

func TestDeep29Observation(t *testing.T) {
	cwd := projectTempDir(t)
	s := Session{Observed: &Observations{}}
	current := func() target {
		t.Helper()
		file, err := resolve(Access{CWD: cwd}, "same.txt", false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = file.root.Close() })
		return file
	}
	check := func(file target, verb string, want harness.Code) {
		t.Helper()
		if got := s.guard(file, verb).Code; got != want {
			t.Fatalf("%s 应得 %q，实际 %q", verb, want, got)
		}
	}
	absent := current()
	check(absent, "edit", "FS_NOT_OBSERVED")
	check(absent, "write", "")
	s.Observed.set(absent.path, nil)
	check(absent, "edit", "FS_NOT_FOUND")
	if err := os.WriteFile(absent.path, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	present := current()
	check(present, "write", "FS_NOT_OBSERVED")
	s.Observed.set(present.path, present.info)
	check(present, "write", "")
	check(present, "edit", "")
	if err := os.Rename(absent.path, filepath.Join(cwd, "old.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(absent.path, []byte("two"), 0600); err != nil {
		t.Fatal(err)
	}
	replaced := current()
	check(replaced, "edit", "FS_STALE_VERSION")
	check(replaced, "write", "FS_STALE_VERSION")
	check(absent, "write", "FS_STALE_VERSION")
	s.Observed = nil
	check(replaced, "edit", "")
}

func TestOnePublisherPerVersion(t *testing.T) {
	cwd := projectTempDir(t)
	if err := os.WriteFile(filepath.Join(cwd, "counter"), []byte("0"), 0600); err != nil {
		t.Fatal(err)
	}
	store := &Store{}
	var sessions []Session
	for range 8 {
		s := Session{Store: store, Config: Defaults(), Observed: &Observations{}, Current: func() Access { return Access{CWD: cwd} }}
		if got := s.read(t.Context(), "counter", nil); got.Code != "" {
			t.Fatal(got.Code)
		}
		sessions = append(sessions, s)
	}
	codes := make(chan harness.Code, len(sessions))
	var work sync.WaitGroup
	for _, s := range sessions {
		work.Go(func() {
			codes <- s.edit(t.Context(), "counter", map[string]any{"old_string": "0", "new_string": "1"}).Code
		})
	}
	work.Wait()
	close(codes)
	won := 0
	for c := range codes {
		switch c {
		case "":
			won++
		case "FS_STALE_VERSION":
		default:
			t.Fatalf("检测版本应该先于匹配旧文字 %s", c)
		}
	}
	if won != 1 {
		t.Fatalf("只能有一个提交者，实际 %d", won)
	}
}
