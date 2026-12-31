package skills

import (
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
)

type locator struct {
	root     root
	relative string
}

func (l locator) dir() string { return filepath.Dir(filepath.Join(l.root.directory(), l.relative)) }

type candidate struct {
	Name, Description string
	Model, User       bool
	at                locator
	bundled           *Bundled
}

// Bundled entries supply their own bodies. A provider may supply a
// directory lazily or manage references without a filesystem at all.
type Bundled struct {
	Definition
	Provider  string
	Resources func() (string, error)
}
type Snapshot struct {
	selected map[string]candidate
	Complete bool
}
type observation struct {
	sources []root
	result  Snapshot
}

// Every published snapshot is immutable. Cache only complete discoveries,
// and invalidate a root when a first-party write could have changed it.
type Registry struct {
	Config  Config
	Bundled []Bundled
	mu      sync.Mutex
	cached  map[string]observation
	order   []string
}

func absent(err error) bool { return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) }

func readAt(dir *os.Root, filename string) (Definition, bool, error) {
	info, err := dir.Stat(filename)
	if absent(err) {
		return Definition{}, false, nil
	}
	if err != nil {
		return Definition{}, false, err
	}
	if !info.Mode().IsRegular() {
		return Definition{}, false, nil
	}
	if info.Size() > MaxFileSize {
		return Definition{}, false, errors.New("skill source too large")
	}
	input, err := dir.Open(filename)
	if err != nil {
		return Definition{}, false, err
	}
	defer input.Close()
	actual, err := input.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(info, actual) {
		return Definition{}, false, errors.New("skill source changed")
	}
	data, err := io.ReadAll(io.LimitReader(input, MaxFileSize+1))
	if err != nil || len(data) > MaxFileSize {
		return Definition{}, false, errors.New("skill read failed")
	}
	d, ok := Parse(string(data))
	return d, ok, nil
}

func openDirectory(r root) (*os.Root, error) {
	base, err := os.OpenRoot(r.base)
	if err != nil {
		return nil, err
	}
	if r.sub == "." {
		return base, nil
	}
	defer base.Close()
	return base.OpenRoot(r.sub)
}

func scan(ctx context.Context, source root) ([]candidate, error) {
	dir, err := openDirectory(source)
	if absent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	// Lowercase ASCII names are the normal package form. Keep discovery order
	// independent from readdir, including when two files declare the same name.
	slices.SortStableFunc(entries, func(a, b os.DirEntry) int {
		return cmp.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name()))
	})
	var out []candidate
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := entry.Name()
		if source.skipSystem && name == ".system" || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if entry.IsDir() {
			name = filepath.Join(name, "SKILL.md")
		} else if !strings.HasSuffix(name, ".md") {
			continue
		}
		d, ok, err := readAt(dir, name)
		if err != nil {
			return nil, err
		}
		// A bad document is not a failed discovery of the rest of this root.
		if ok {
			out = append(out, candidate{Name: d.Name, Description: d.Description, Model: d.Model, User: d.User, at: locator{source, name}})
		}
	}
	return out, nil
}

// addRoot consumes one root at a time, in ascending rank. The first
// candidate wins regardless of which form of invocation it permits.
func (s *Snapshot) addRoot(docs []candidate) {
	for _, doc := range docs {
		if _, exists := s.selected[doc.Name]; !exists {
			s.selected[doc.Name] = doc
		}
	}
}

func (r *Registry) Snapshot(ctx context.Context, cwd string) (Snapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if r.Config.Local != nil && !r.Config.Local.Watch {
		if entry, ok := r.cached[cwd]; ok {
			return entry.result, nil
		}
	}
	roots := r.Config.Local.roots(cwd)
	picked := Snapshot{selected: map[string]candidate{}, Complete: true}
	for _, base := range roots {
		docs, err := scan(ctx, base)
		if ctx.Err() != nil {
			return Snapshot{}, ctx.Err()
		}
		if err != nil {
			picked.Complete = false
			continue
		}
		picked.addRoot(docs)
	}
	for i := range r.Bundled {
		d := &r.Bundled[i]
		picked.addRoot([]candidate{{Name: d.Name, Description: d.Description, Model: d.Model, User: d.User, bundled: d}})
	}
	if picked.Complete && r.Config.Local != nil && !r.Config.Local.Watch {
		if r.cached == nil {
			r.cached = map[string]observation{}
		}
		r.cached[cwd] = observation{roots, picked}
		r.order = append(r.order, cwd)
		if len(r.order) > max(1, r.Config.CacheLimit) {
			delete(r.cached, r.order[0])
			r.order = r.order[1:]
		}
	}
	return picked, nil
}

func (r *Registry) Observe(path string) {
	if r.Config.Local == nil || r.Config.Local.Watch {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, item := range r.cached {
		for _, src := range item.sources {
			rel, err := filepath.Rel(src.directory(), path)
			if err != nil || !filepath.IsLocal(rel) {
				continue
			}
			parts := strings.Split(rel, string(filepath.Separator))
			if src.skipSystem && parts[0] == ".system" {
				continue
			}
			if len(parts) == 1 && strings.HasSuffix(parts[0], ".md") || len(parts) == 2 && parts[1] == "SKILL.md" {
				r.cached = nil
				r.order = nil
				return
			}
		}
	}
}

type Load struct {
	Directory, Name, Body string
	Provider              string
}

const (
	Missing   = "SKILL_NOT_FOUND"
	Forbidden = "SKILL_NOT_MODEL_INVOCABLE"
)

// Never trust an invocation flag found only during discovery. The file can
// change between the request that lists a skill and the tool that loads it.
func (r *Registry) Load(ctx context.Context, s Snapshot, name string, model bool) (Load, string) {
	origin, ok := s.selected[name]
	if !ok || r.Config.Exclude[name] || ctx.Err() != nil {
		return Load{}, Missing
	}
	if model && !origin.Model {
		return Load{}, Forbidden
	}
	if d := origin.bundled; d != nil {
		if !model && !d.User {
			return Load{}, Missing
		}
		value := Load{Name: d.Name, Body: d.Body, Provider: d.Provider}
		if d.Resources != nil {
			dir, e := d.Resources()
			if e != nil || ctx.Err() != nil {
				return Load{}, Missing
			}
			value.Directory = dir
		}
		return value, ""
	}
	dir, err := openDirectory(origin.at.root)
	if err != nil {
		return Load{}, Missing
	}
	defer dir.Close()
	d, ok, err := readAt(dir, origin.at.relative)
	if err != nil || !ok || ctx.Err() != nil {
		return Load{}, Missing
	}
	if d.Name != name {
		// The path still exists but no longer denotes the selected definition.
		// Forget the old index. Never run a new name through this request.
		r.Observe(filepath.Join(origin.at.root.directory(), origin.at.relative))
		return Load{}, Missing
	}
	if model && !d.Model {
		return Load{}, Forbidden
	}
	if !model && !d.User {
		return Load{}, Missing
	}
	return Load{Directory: origin.at.dir(), Name: d.Name, Body: d.Body}, ""
}
