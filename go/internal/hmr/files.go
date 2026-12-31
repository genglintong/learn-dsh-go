// Package hmr coordinates changes to a running profile. Its public paths
// are native file names. Hosts convert between file URLs and paths at the edge.
package hmr

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const timestampResolution = 2 * time.Second

type Identity struct{ info os.FileInfo }

func identity(path string) Identity {
	info, _ := os.Stat(path)
	return Identity{info}
}
func (a Identity) equal(b Identity) bool {
	if a.info == nil || b.info == nil {
		return a.info == nil && b.info == nil
	}
	return os.SameFile(a.info, b.info) && a.info.Size() == b.info.Size() && a.info.ModTime().Equal(b.info.ModTime())
}

// FileTime samples the filesystem clock, whose precision may differ from
// time.Now. A clock failure should not leave a marker or break the host.
func FileTime() time.Time {
	f, err := os.CreateTemp("", "dsh-hmr-clock-*")
	if err != nil {
		return time.Now()
	}
	defer os.Remove(f.Name())
	info, e := f.Stat()
	_ = f.Close()
	if e != nil {
		return time.Now()
	}
	return info.ModTime()
}

type ModuleFiles struct {
	mu      sync.Mutex
	records map[string]Identity
	at      time.Time
}

type Comparison struct {
	Stale []string
	Seen  map[string]Identity
}
type Observation struct {
	At       time.Time
	Seen     map[string]Identity
	Retained map[string]bool
}

func NewModuleFiles() *ModuleFiles {
	return &ModuleFiles{records: map[string]Identity{}, at: time.Now()}
}

func (f *ModuleFiles) Compare(paths []string) Comparison {
	f.mu.Lock()
	defer f.mu.Unlock()
	result := Comparison{Seen: map[string]Identity{}}
	for _, path := range paths {
		if _, exists := result.Seen[path]; exists {
			continue
		}
		fresh := identity(path)
		result.Seen[path] = fresh
		before, known := f.records[path]
		if fresh.info == nil || known && !fresh.equal(before) || !known && !fresh.info.ModTime().Before(f.at.Add(-timestampResolution)) {
			result.Stale = append(result.Stale, path)
		}
	}
	return result
}

func (f *ModuleFiles) Observe(paths []string, options Observation) {
	f.mu.Lock()
	defer f.mu.Unlock()
	at := options.At
	if at.IsZero() {
		at = FileTime()
	}
	records := make(map[string]Identity, len(paths))
	for _, path := range paths {
		if options.Retained[path] {
			records[path] = f.records[path]
			continue
		}
		if before, ok := options.Seen[path]; ok {
			records[path] = before
			continue
		}
		next := identity(path)
		if next.info != nil && next.info.ModTime().After(at) {
			next = Identity{}
		}
		records[path] = next
	}
	f.records = records
	f.at = at
}
func (f *ModuleFiles) Refresh(paths []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.records == nil {
		f.records = map[string]Identity{}
	}
	for _, path := range paths {
		f.records[path] = identity(path)
	}
}

func ProfileRoots(dir string) ([]string, error) {
	root, e := filepath.EvalSymlinks(dir)
	if e != nil {
		return nil, e
	}
	roots := []string{root}
	base := filepath.Join(root, "node_modules")
	names, e := os.ReadDir(base)
	if os.IsNotExist(e) {
		return roots, nil
	}
	if e != nil {
		return nil, e
	}
	link := func(path string) {
		if s, e := os.Lstat(path); e == nil && s.Mode()&os.ModeSymlink != 0 {
			if real, e := filepath.EvalSymlinks(path); e == nil && !slices.Contains(roots, real) {
				roots = append(roots, real)
			}
		}
	}
	for _, name := range names {
		path := filepath.Join(base, name.Name())
		if !strings.HasPrefix(name.Name(), "@") {
			link(path)
			continue
		}
		children, e := os.ReadDir(path)
		if e != nil {
			return nil, e
		}
		for _, child := range children {
			link(filepath.Join(path, child.Name()))
		}
	}
	return roots, nil
}

func within(root, dir string) bool {
	relative, e := filepath.Rel(root, dir)
	return e == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator))
}
func PackageManifests(file string, roots []string) []string {
	var out []string
	for dir := filepath.Dir(file); slices.ContainsFunc(roots, func(root string) bool { return within(root, dir) }); dir = filepath.Dir(dir) {
		path := filepath.Join(dir, "package.json")
		if _, e := os.Stat(path); e == nil {
			out = append(out, path)
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return out
}
