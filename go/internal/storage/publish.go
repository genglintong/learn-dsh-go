package storage

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func (u *jsonUnit) syncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, e := u.root.Open(dir)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}

// The directory sync happens after the rename. If that sync fails, going
// back to the previous in-memory value would make a claim we cannot prove.
func (u *jsonUnit) publish(path string, doc any) error {
	data, e := json.MarshalIndent(doc, "", "  ")
	if e != nil {
		return ErrInvalid
	}
	dir := filepath.Dir(path)
	if e = u.ensure(dir); e != nil {
		return e
	}
	tmp := filepath.Join(dir, "."+rand.Text()+".tmp")
	f, e := u.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer func() {
		if tmp != "" {
			_ = u.root.Remove(tmp)
		}
	}()
	_, e = f.Write(append(data, '\n'))
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if e = u.root.Rename(tmp, path); e != nil {
		return e
	}
	tmp = ""
	if u.syncDir(dir) != nil {
		return ErrUncertain
	}
	return nil
}

func (u *jsonUnit) Backup(table, key string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.failure != nil {
		return u.failure
	}
	if u.spec.Layout != PerRecord {
		return ErrInvalid
	}
	if _, ok := u.spec.Tables[table]; !ok {
		return ErrTable
	}
	if !recordKey.MatchString(key) {
		return ErrKey
	}
	path := filepath.Join(u.spec.Name, table, key+".json")
	base := path + ".bak." + time.Now().Format("200601021504")
	dst := base
	for i := 1; ; i++ {
		_, e := u.root.Lstat(dst)
		if errors.Is(e, fs.ErrNotExist) {
			break
		}
		if e != nil {
			return e
		}
		dst = fmt.Sprintf("%s-%d", base, i)
	}
	if e := u.root.Rename(path, dst); e != nil {
		return e
	}
	return u.syncDir(filepath.Dir(path))
}

type move struct{ from, to string }

func (u *jsonUnit) remove(dir string, batch []Change) error {
	var staged []move
	undo := func(cause error) error {
		var restore error
		for i := len(staged) - 1; i >= 0; i-- {
			m := staged[i]
			restore = errors.Join(restore, u.root.Rename(m.to, m.from))
		}
		if len(staged) > 0 {
			restore = errors.Join(restore, u.syncDir(dir))
		}
		if restore != nil {
			return ErrUncertain
		}
		return cause
	}
	for _, c := range batch {
		path := filepath.Join(dir, c.Key+".json")
		st, e := u.root.Lstat(path)
		if errors.Is(e, fs.ErrNotExist) {
			continue
		}
		if e != nil {
			return undo(e)
		}
		if !st.Mode().IsRegular() {
			return undo(ErrMalformed)
		}
		m := move{path, path + ".deleting"}
		if e = u.root.Rename(m.from, m.to); e != nil {
			return undo(e)
		}
		staged = append(staged, m)
	}
	if len(staged) == 0 {
		return nil
	}
	if e := u.syncDir(dir); e != nil {
		return undo(e)
	}
	for _, m := range staged {
		_ = u.root.Remove(m.to)
	}
	return nil
}
