package atomicwrite

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

var ErrIO = errors.New("atomic write failed")

// Publish writes a private sibling first. After rename, callers can observe
// only a complete old or new document, even if a reader never took the lock.
func Publish(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp := filepath.Join(dir, ".patch-"+rand.Text())
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return ErrIO
	}
	defer os.Remove(tmp)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if errors.Join(err, f.Close()) != nil || os.Rename(tmp, path) != nil {
		return ErrIO
	}
	if runtime.GOOS != "windows" {
		parent, err := os.Open(dir)
		if err != nil {
			return ErrIO
		}
		defer parent.Close()
		if parent.Sync() != nil {
			return ErrIO
		}
	}
	return nil
}
