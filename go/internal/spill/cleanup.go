package spill

import (
	"os"
	"path/filepath"
	"time"
)

// Require canonical, non-link directories with protected write permissions.
func privateDir(path string) bool {
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && owned(info) && info.Mode().Perm()&0022 == 0
}

func protected(path string) bool {
	if !privateDir(path) {
		return false
	}
	for child := path; ; {
		parent := filepath.Dir(child)
		if parent == child {
			return true
		}
		st, err := os.Lstat(parent)
		if err != nil || !st.IsDir() {
			return false
		}
		if st.Mode().Perm()&0022 != 0 {
			file, err := os.Lstat(child)
			if st.Mode()&os.ModeSticky == 0 || err != nil || !owned(file) {
				return false
			}
		}
		child = parent
	}
}

// Expiry is deliberately narrower than the upstream host sweep. Only the
// configured root, matching buckets and store-shaped regular files qualify.
// Remove never recursively descends an unrecognized directory.
func sweep(path string, cutoff time.Time) {
	if !protected(path) {
		return
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return
	}
	names, err := dir.Readdirnames(-1)
	dir.Close()
	if err != nil {
		return
	}
	for _, name := range names {
		if !bucketName.MatchString(name) || !privateDir(filepath.Join(path, name)) {
			continue
		}
		account, err := root.OpenRoot(name)
		if err != nil {
			continue
		}
		dropExpired(account, cutoff)
		account.Close()
		// An unrecognized file, a symlink, or a concurrent writer keeps it alive.
		_ = root.Remove(name)
	}
}

func dropExpired(dir *os.Root, cutoff time.Time) {
	f, err := dir.Open(".")
	if err != nil {
		return
	}
	files, err := f.Readdirnames(-1)
	f.Close()
	if err != nil {
		return
	}
	for _, name := range files {
		if !filename.MatchString(name) {
			continue
		}
		info, err := dir.Lstat(name)
		if err == nil && info.Mode().IsRegular() && owned(info) && info.ModTime().Before(cutoff) {
			_ = dir.Remove(name)
		}
	}
}
