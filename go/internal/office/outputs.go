package office

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// The store tracks only files created by this service. A session ending
// must not clean another process's outputs or a copy made by the user.
type output struct {
	file  string
	size  int
	timer *time.Timer
}
type outputStore struct {
	home  string
	mu    sync.Mutex
	items []*output
	bytes int
}

func (o *outputStore) remove(entry *output) {
	i := slices.Index(o.items, entry)
	if i < 0 {
		return
	}
	entry.timer.Stop()
	// Never recursively delete a directory that the user can reach.
	_ = os.Remove(entry.file)
	_ = os.Remove(filepath.Dir(entry.file))
	_ = os.Remove(filepath.Dir(filepath.Dir(entry.file)))
	o.items = slices.Delete(o.items, i, i+1)
	o.bytes -= entry.size
}
func (o *outputStore) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	for len(o.items) > 0 {
		o.remove(o.items[0])
	}
}
func (o *outputStore) save(owner, name string, data []byte) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.home == "" || !filepath.IsAbs(o.home) || filepath.Base(name) != name {
		return "", errors.New("invalid output directory")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = id[6]&15 | 64
	id[8] = id[8]&63 | 128
	uuid := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	dir := o.home
	for _, part := range []string{"office-kit", "outputs", fmt.Sprintf("session-%.24x", sha256.Sum256([]byte(owner))), uuid} {
		dir = filepath.Join(dir, part)
		err := os.Mkdir(dir, 0700)
		if err != nil && (!os.IsExist(err) || part == uuid) {
			return "", err
		}
		fi, err := os.Lstat(dir)
		if err != nil || !fi.IsDir() {
			return "", errors.New("invalid output directory")
		}
	}
	file := filepath.Join(dir, name)
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(file)
		_ = os.Remove(dir)
		return "", err
	}
	for o.bytes+len(data) > 512<<20 && len(o.items) > 0 {
		o.remove(o.items[0])
	}
	entry := &output{file: file, size: len(data)}
	entry.timer = time.AfterFunc(24*time.Hour, func() { o.mu.Lock(); defer o.mu.Unlock(); o.remove(entry) })
	o.bytes += entry.size
	o.items = append(o.items, entry)
	return file, nil
}
