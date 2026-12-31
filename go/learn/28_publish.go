package learn

import (
	"crypto/rand"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// PublishNew is the create-only half of the writer. The caller opens the
// parent first. Do not expose the destination while input may still fail.
func PublishNew(dir *os.Root, name string, src io.Reader) error {
	if !filepath.IsLocal(name) || name == "." || filepath.Base(name) != name {
		return fs.ErrInvalid
	}
	tmp := ".draft-" + rand.Text()
	file, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(tmp)
	_, err = io.Copy(file, src)
	if err == nil {
		err = file.Sync()
	}
	if closed := file.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return dir.Link(tmp, name)
}
