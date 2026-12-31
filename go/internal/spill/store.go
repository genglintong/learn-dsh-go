// Package spill retains large tool results in a host-selected local store.
// File references are returned only after a complete, successful write.
package spill

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

const Hint = "Use read with offset/limit, or grep this path to search within it."

type Config struct {
	Enabled bool
	Root    string
	Days    int
	Tokens  *int
}

type Store struct {
	Config Config
	once   sync.Once
	root   string
}

type Ref struct {
	Locator string
	Bytes   int
}

// The original walks JavaScript UTF-16 units. Preserve non-ASCII names
// without allowing the suggested name to supply a path component.
func Segment(raw string) string {
	switch raw {
	case "":
		return "~"
	case ".":
		return "~002E"
	case "..":
		return "~002E~002E"
	}
	const digits = "0123456789ABCDEF"
	var name strings.Builder
	for _, n := range utf16.Encode([]rune(raw)) {
		switch {
		case n >= 'a' && n <= 'z' || n >= 'A' && n <= 'Z' || n >= '0' && n <= '9' || n == '.' || n == '-' || n == '_':
			name.WriteByte(byte(n))
		default:
			name.WriteByte('~')
			for _, shift := range []uint{12, 8, 4, 0} {
				name.WriteByte(digits[(n>>shift)&15])
			}
		}
	}
	return name.String()
}

func Bucket(owner string) string {
	digest := sha256.Sum256([]byte(owner))
	return "session-" + hex.EncodeToString(digest[:6])
}

func nonce(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func privateRoot() string {
	parent, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return ""
	}
	for tries := 0; tries < 5; tries++ {
		path := filepath.Join(parent, "dsh-spill-"+nonce(3))
		if err := os.Mkdir(path, 0700); err == nil {
			return path
		} else if !errors.Is(err, fs.ErrExist) {
			return ""
		}
	}
	return ""
}

// Initialize on first use, shared by concurrent sessions in this process.
// A course process never sweeps unrelated temporary roots.
func (s *Store) Start() {
	if s == nil || !s.Config.Enabled {
		return
	}
	s.once.Do(func() {
		if s.Config.Root == "" {
			s.root = privateRoot()
			return
		}
		path, err := filepath.Abs(s.Config.Root)
		if err != nil {
			return
		}
		s.root = path
		if s.Config.Days > 0 {
			sweep(path, time.Now().AddDate(0, 0, -s.Config.Days))
		}
	})
}

var filename = regexp.MustCompile(`^[0-9a-f]{12}-[a-zA-Z0-9.~_-]+$`)
var bucketName = regexp.MustCompile(`^session-[0-9a-f]{12}$`)

// Resolve only the dedicated root and session directory; do not use a
// shell, search a parent, or grant read access to the root as a whole.
func (s *Store) location(owner string) string {
	if s == nil || !s.Config.Enabled || owner == "" {
		return ""
	}
	s.Start()
	if s.root == "" {
		return ""
	}
	return filepath.Join(s.root, Bucket(owner))
}

func (s *Store) ReadDir(owner, path string) string {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || !filename.MatchString(filepath.Base(path)) {
		return ""
	}
	dir := s.location(owner)
	if dir == "" || dir != filepath.Dir(path) || !privateDir(filepath.Dir(dir)) || !privateDir(dir) {
		return ""
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !owned(info) || info.Mode().Perm()&0022 != 0 {
		return ""
	}
	return dir
}

func (s *Store) Save(owner, name, content string) (Ref, error) {
	dir := s.location(owner)
	if dir == "" {
		return Ref{}, fs.ErrPermission
	}
	path := nonce(6) + "-" + Segment(name)
	for retry := 0; retry < 2; retry++ {
		if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
			return Ref{}, err
		}
		if !privateDir(filepath.Dir(dir)) {
			return Ref{}, fs.ErrPermission
		}
		if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return Ref{}, err
		}
		if !privateDir(dir) {
			return Ref{}, fs.ErrPermission
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return Ref{}, err
		}
		ref, err := writeOnce(root, dir, path, content)
		root.Close()
		if !errors.Is(err, fs.ErrNotExist) {
			return ref, err
		}
	}
	return Ref{}, fs.ErrNotExist
}

func writeOnce(root *os.Root, dir, path, content string) (Ref, error) {
	f, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return Ref{}, err
	}
	_, writeErr := f.WriteString(content)
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		_ = root.Remove(path)
		return Ref{}, err
	}
	return Ref{Locator: filepath.Join(dir, path), Bytes: len(content)}, nil
}
