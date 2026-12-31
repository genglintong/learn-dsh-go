package plugin

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dsh-lesson/internal/atomicwrite"
)

const pnpmLock = "pnpm-lock.yaml"

type profileBackup struct {
	manifest, lock []byte
}

func (m *Manager) backup() (profileBackup, error) {
	a, e := optionalFile(m.userFile("package.json"), 4<<20)
	if e != nil || a == nil {
		return profileBackup{}, ErrManifest
	}
	b, e := optionalFile(m.userFile(pnpmLock), 16<<20)
	return profileBackup{a, b}, e
}
func (m *Manager) restore(b profileBackup) error {
	// An absent lockfile is different from an empty one.
	write := func(name string, content []byte) error {
		path := m.userFile(name)
		current, e := optionalFile(path, 16<<20)
		if e == nil && (current == nil) == (content == nil) && bytes.Equal(current, content) {
			return nil
		}
		if content == nil {
			if e != nil {
				return e
			}
			return os.Remove(path)
		}
		return atomicwrite.Publish(path, content)
	}
	return errors.Join(write("package.json", b.manifest), write(pnpmLock, b.lock))
}
func (m *Manager) repairPackageTree(b profileBackup, r *Change) error {
	r.Repair = "failed"
	if e := m.restore(b); e != nil {
		return e
	}
	mode := "--config.lockfile=false"
	if b.lock != nil {
		mode = "--frozen-lockfile"
	}
	ctx, cancel := context.WithTimeout(m.packages.ctx, min(m.opts.Packages.IdleTimeout, 2*time.Minute))
	defer cancel()
	res, e := m.invokePackage(ctx, true, "install", mode)
	if e == nil && res.ok() {
		r.Repair = "restored"
	}
	return e
}
func (m *Manager) preflight(ctx context.Context, spec Spec, registry *string) error {
	var data Fields
	switch spec.Kind {
	case "path":
		dir, e := m.localPackagePath(spec.Path)
		if e != nil || !localFile(dir, "package.json") {
			return ErrSpec
		}
		data, e = readManifest(filepath.Join(dir, "package.json"))
		if e != nil {
			return ErrManifest
		}
	case "registry":
		r, e := m.ask(ctx, spec, []string{"name", "version", "engines", "peerDependencies"}, []*string{registry})
		if e != nil {
			return e
		}
		data = r.item()
	default:
		return nil
	}
	if data == nil {
		return nil
	}
	issue, e := EvaluateCompatibility(data, ReadCompatibility(m.opts.Dir).Exemptions, RuntimeVersion)
	// Lookup is best effort. The materialized package is always checked again.
	if e == nil && issue != nil && !issue.Exempted {
		return ErrIncompatible
	}
	return nil
}

type installedFile struct {
	spec string
	raw  []byte
	dir  string
}

func (m *Manager) directFiles(manifest manifestView) (map[string]installedFile, error) {
	out := map[string]installedFile{}
	for _, key := range []string{"devDependencies", "dependencies", "optionalDependencies"} {
		for name, spec := range object(manifest.data[key]) {
			if !packageName.MatchString(name) || len(name) > 214 || text(spec) == "" {
				return nil, ErrManifest
			}
			path := filepath.Join(m.opts.Dir, "node_modules", filepath.FromSlash(name))
			location, e := filepath.EvalSymlinks(path)
			if errors.Is(e, os.ErrNotExist) {
				continue
			}
			if e != nil {
				return nil, ErrManifest
			}
			if !under(m.opts.Dir, location) {
				if _, e = m.localPackagePath(location); e != nil {
					return nil, ErrManifest
				}
			}
			raw, e := optionalFile(filepath.Join(location, "package.json"), 4<<20)
			if e != nil {
				return nil, e
			}
			if raw != nil {
				out[name] = installedFile{text(spec), raw, location}
			}
		}
	}
	return out, nil
}
func (m *Manager) checkMembers(layer *packageLayer, rules map[string][]string) error {
	if layer.definition == nil {
		return nil
	}
	if e := layer.readPatches(); e != nil {
		return e
	}
	rows, _ := DeclaredRows(layer.patches, nil)
	seen := map[string]bool{}
	for _, row := range rows {
		name := row.ModuleName
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
			continue
		}
		parts := strings.Split(name, "/")
		count := 1
		if strings.HasPrefix(name, "@") {
			count = 2
		}
		if len(parts) < count {
			continue
		}
		name = strings.Join(parts[:count], "/")
		if !packageName.MatchString(name) || seen[name] {
			continue
		}
		seen[name] = true
		for _, base := range []string{layer.dir, m.opts.Dir} {
			child := filepath.Join(base, "node_modules", filepath.FromSlash(name))
			dir, e := filepath.EvalSymlinks(child)
			if os.IsNotExist(e) {
				continue
			}
			if e != nil || !under(m.opts.Dir, dir) || !localFile(dir, "package.json") {
				return ErrManifest
			}
			data, e := readManifest(filepath.Join(dir, "package.json"))
			if e != nil {
				return e
			}
			issue, e := EvaluateCompatibility(data, rules, RuntimeVersion)
			if e != nil {
				return e
			}
			if issue != nil && !issue.Exempted {
				return ErrIncompatible
			}
			break
		}
	}
	return nil
}
func (m *Manager) verifyPackageFiles(before map[string]installedFile, after manifestView, want *PackageIdentity) error {
	files, e := m.directFiles(after)
	if e != nil {
		return e
	}
	rules := ReadCompatibility(m.opts.Dir).Exemptions
	if want != nil {
		if _, found := files[want.Name]; !found {
			return failure("unexpected-package")
		}
	}
	var reason error
	for name, f := range files {
		old, existed := before[name]
		untouched := existed && old.spec == f.spec && bytes.Equal(old.raw, f.raw)
		if want != nil && name != want.Name && !untouched {
			return failure("unexpected-package")
		}
		if untouched && (want == nil || name != want.Name) {
			continue
		}
		data, e := readManifest(filepath.Join(f.dir, "package.json"))
		if e != nil {
			return e
		}
		definition := object(object(data["dsh"])["bundle"])
		if want != nil && name == want.Name {
			if text(data["name"]) != name || text(data["version"]) != want.Version {
				return failure("unexpected-package")
			}
			if definition == nil || definition["patch"] == nil {
				return failure("not-bundle")
			}
		}
		issue, e := EvaluateCompatibility(data, rules, RuntimeVersion)
		if e != nil {
			return e
		}
		if issue != nil && !issue.Exempted {
			reason = ErrIncompatible
		}
		if e = m.checkMembers(&packageLayer{dir: f.dir, info: data, definition: definition}, rules); e != nil {
			return e
		}
	}
	return reason
}
func installedName(before, after manifestView, known string) (string, error) {
	prev := object(before.data["dependencies"])
	next := object(after.data["dependencies"])
	var changed []string
	for name, v := range next {
		if v != prev[name] {
			changed = append(changed, name)
		}
	}
	if len(changed) == 0 && known != "" && next[known] != nil {
		return known, nil
	}
	if len(changed) != 1 {
		return "", failure("ambiguous-install")
	}
	return changed[0], nil
}
