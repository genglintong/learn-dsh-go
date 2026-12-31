package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"dsh-lesson/internal/atomicwrite"
	"dsh-lesson/internal/profile"
)

const prefix = "@deepseek-ai/dsh-"

var templates = map[string][]string{
	"sdk-minimal": {prefix + "sdk-minimal"},
	"headless":    {prefix + "base", prefix + "headless"},
	"acp":         {prefix + "base", prefix + "acp-app"},
	"sdk":         {prefix + "base", prefix + "sdk-app"},
	"web":         {prefix + "base", prefix + "web-app"},
}

type Row = profile.Row
type Selection struct {
	Dir     string
	Bundles []string
}

func profilePath(home, name string) (string, error) {
	if strings.ContainsFunc(home, unicode.IsControl) || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") || strings.ContainsFunc(name, unicode.IsControl) || strings.EqualFold(name, "node_modules") || strings.EqualFold(name, "desktop") || !filepath.IsLocal(name) {
		return "", invalid
	}
	return filepath.Join(home, "profiles", name), nil
}

// Only migrate the exact list shipped by the older headless release.
// Editing a user-selected order would change which plugin receives a patch.
func normalize(name string, selected []string) []string {
	if name == "headless" && slices.Equal(selected, []string{prefix + "base", prefix + "web-app", prefix + "headless"}) {
		return slices.Clone(templates[name])
	}
	kept := []string{}
	for _, v := range selected {
		switch v {
		case prefix + "experimental-schedule-bundle", prefix + "experimental-agent-team-profile", prefix + "personalized-recommendations":
			continue
		}
		kept = append(kept, v)
	}
	return kept
}

func createProfile(path, name string, bundles []string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(Row{"name": "dsh-profile-" + name, "private": true, "dependencies": Row{}, "dsh": Row{"profile": Row{"bundles": bundles}}}, "", "  ")
	// Write the manifest last. A following reader never sees a half-created
	// directory as an initialized profile.
	for _, f := range []struct{ file, content string }{
		{profile.PatchFile, "[]\n"}, {"pnpm-workspace.yaml", "packages:\n  - .\n\nnodeLinker: hoisted\nautoInstallPeers: false\n"}, {"package.json", string(data) + "\n"},
	} {
		file := filepath.Join(path, f.file)
		if info, e := os.Lstat(file); e == nil {
			if !info.Mode().IsRegular() {
				return invalid
			}
			continue
		} else if !os.IsNotExist(e) {
			return e
		}
		if e := atomicwrite.Publish(file, []byte(f.content)); e != nil {
			return e
		}
	}
	return nil
}

type renameOp func(string, string) error

// On a failed second rename, never overwrite a concurrent winner. The caller
// keeps staging if it still contains the only copy of the previous profile.
func commitReplacement(dir, fresh, previous string, move renameOp) error {
	err := move(dir, previous)
	moved := err == nil
	if !moved && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err = move(fresh, dir); err == nil {
		return nil
	}
	if _, e := os.Lstat(dir); moved && errors.Is(e, os.ErrNotExist) {
		return errors.Join(err, move(previous, dir))
	}
	return err
}

func replaceProfile(dir, name, from string) error {
	staging, e := os.MkdirTemp(filepath.Dir(dir), ".staging-")
	if e != nil {
		return e
	}
	previous := filepath.Join(staging, "previous")
	fresh := filepath.Join(staging, "new", name)
	published := false
	defer func() {
		if _, err := os.Lstat(previous); published || os.IsNotExist(err) {
			_ = os.RemoveAll(staging)
		}
	}()
	if e = createProfile(fresh, name, templates[from]); e != nil {
		return e
	}
	e = commitReplacement(dir, fresh, previous, os.Rename)
	published = e == nil
	return e
}

func lockProfile(home, dir string) (func(), error) {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return nil, invalid
	}
	if info, e := os.Lstat(parent); e != nil || !info.IsDir() {
		return nil, invalid
	}
	// Store locks outside the selectable profile names. The same lock survives
	// directory replacement and coordinates both course implementations.
	locks := filepath.Join(home, ".profile-locks")
	if os.MkdirAll(locks, 0700) != nil {
		return nil, invalid
	}
	if info, e := os.Lstat(locks); e != nil || !info.IsDir() {
		return nil, invalid
	}
	release, e := atomicwrite.Acquire(context.Background(), filepath.Join(locks, filepath.Base(dir)))
	if e != nil {
		return nil, invalid
	}
	if info, e := os.Lstat(dir); e == nil && !info.IsDir() || e != nil && !os.IsNotExist(e) {
		release()
		return nil, invalid
	}
	return release, nil
}

func (r Request) Prepare(home string) (Selection, error) {
	dir, err := profilePath(home, r.Name)
	if err != nil {
		return Selection{}, err
	}
	if r.From != "" {
		if _, ok := templates[r.From]; !ok {
			return Selection{}, errors.New("unknown default profile")
		}
		for key := range templates {
			if strings.EqualFold(key, r.Name) {
				return Selection{}, errors.New("cannot replace a shipped profile")
			}
		}
	}
	release, err := lockProfile(home, dir)
	if err != nil {
		return Selection{}, err
	}
	defer release()
	if r.From != "" {
		if err = replaceProfile(dir, r.Name, r.From); err != nil {
			return Selection{}, invalid
		}
	}
	file := filepath.Join(dir, "package.json")
	if _, e := os.Lstat(file); os.IsNotExist(e) {
		bundles, ok := templates[r.Name]
		if !ok {
			return Selection{}, errors.New("profile does not exist")
		}
		if createProfile(dir, r.Name, bundles) != nil {
			return Selection{}, invalid
		}
	}
	selected, err := readManifest(dir, r.Name)
	if err != nil {
		return Selection{}, err
	}
	// The loader can write the previous composed tree here. Its only role
	// on a fresh launch is to anchor relative include URLs.
	root := filepath.Join(dir, "cordis.yml")
	if info, e := os.Lstat(root); e == nil && !info.Mode().IsRegular() || e != nil && !os.IsNotExist(e) {
		return Selection{}, invalid
	}
	if atomicwrite.Publish(root, []byte("[]\n")) != nil {
		return Selection{}, invalid
	}
	return selected, nil
}

func readManifest(dir, name string) (Selection, error) {
	path := filepath.Join(dir, "package.json")
	raw, err := readFile(path, false)
	var data Row
	if err != nil || json.Unmarshal(raw, &data) != nil || data == nil {
		return Selection{}, invalid
	}
	dsh, _ := data["dsh"].(Row)
	spec, _ := dsh["profile"].(Row)
	var selected []string
	if array, exists := spec["bundles"]; exists {
		values, ok := array.([]any)
		if !ok {
			return Selection{}, invalid
		}
		for _, v := range values {
			name, ok := v.(string)
			if !ok || name == "" || strings.ContainsFunc(name, unicode.IsControl) {
				return Selection{}, invalid
			}
			selected = append(selected, name)
		}
	}
	next := normalize(name, selected)
	if !slices.Equal(next, selected) {
		spec["bundles"] = next
		doc, _ := json.MarshalIndent(data, "", "  ")
		if atomicwrite.Publish(path, append(doc, '\n')) != nil {
			return Selection{}, invalid
		}
	}
	return Selection{dir, next}, nil
}
