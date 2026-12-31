//go:build darwin || linux

package filelock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Change the name after the kernel granted the first lock. A successful
// flock alone says nothing about the file that the next writer will open.
func TestSessionReopen(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changes int
		remove  bool
		want    int
	}{
		{"stable", 0, false, 1},
		{"moved twice", 2, false, 3},
		{"missing", 1, true, 2},
		{"always moved", 3, false, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := filepath.Join(t.TempDir(), "session.lock")
			attempts := 0
			var retired []string
			held, err := acquireSession(name, func(path string) (os.FileInfo, error) {
				attempts++
				if attempts <= tc.changes {
					retired = append(retired, fmt.Sprintf("%s.%d", name, attempts))
					if err := os.Rename(path, retired[len(retired)-1]); err != nil {
						t.Fatal(err)
					}
					if !tc.remove {
						if err := os.WriteFile(path, nil, 0600); err != nil {
							t.Fatal(err)
						}
					}
				}
				return os.Lstat(path)
			})
			if attempts != tc.want {
				t.Fatalf("opened %d times, want %d", attempts, tc.want)
			}
			if tc.changes == 3 {
				if held != nil || !errors.Is(err, ErrBusy) {
					t.Fatal("must stop after three unstable names")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				rival, err := acquireSession(name, func(string) (os.FileInfo, error) {
					t.Fatal("busy lock must fail before checking the name")
					return nil, nil
				})
				if rival != nil || !errors.Is(err, ErrBusy) {
					t.Fatal("current file must be protected")
				}
				if err := held.Close(); err != nil {
					t.Fatal(err)
				}
			}
			for _, candidate := range append(retired, name) {
				other, err := AcquireSession(candidate)
				if err != nil {
					t.Fatalf("a replaced file still has an owner: %v", err)
				}
				other.Close()
			}
			t.Logf("path changed %d times, verified %d times", tc.changes, attempts)
		})
	}
}

func TestSessionRefusesAliasAndIOFailure(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, "session.lock")
	target := filepath.Join(dir, "untouched")
	if err := os.Symlink(target, lock); err != nil {
		t.Fatal(err)
	}
	if f, err := AcquireSession(lock); err == nil || errors.Is(err, ErrBusy) || f != nil {
		t.Fatal("refuse a symlink")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("opening a dangling lock link created a target")
	}
	calls := 0
	name := filepath.Join(dir, "other.lock")
	_, err := acquireSession(name, func(string) (os.FileInfo, error) {
		calls++
		return nil, os.ErrPermission
	})
	if !errors.Is(err, os.ErrPermission) || calls != 1 {
		t.Fatal("permission errors must not be retried")
	}
	f, err := AcquireSession(name)
	if err != nil {
		t.Fatal("verification left the lock open")
	}
	f.Close()
}
