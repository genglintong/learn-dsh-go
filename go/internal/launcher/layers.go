package launcher

import (
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"dsh-lesson/internal/plugin"
	"dsh-lesson/internal/profile"
	"dsh-lesson/profiles"
)

type Layer struct {
	Label   string
	Patches []Row
}

func readFile(path string, optional bool) ([]byte, error) {
	info, e := os.Lstat(path)
	if optional && errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	const limit = 4 << 20
	if e != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, invalid
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, invalid
	}
	defer f.Close()
	actual, e := f.Stat()
	if e != nil || !os.SameFile(info, actual) || !actual.Mode().IsRegular() || actual.Size() > limit {
		return nil, invalid
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(b)) != actual.Size() || !utf8.Valid(b) {
		return nil, invalid
	}
	return b, nil
}

// ReadOverlay also limits the real SDK and one-shot boot paths, where files
// are interpreted by the runtime rather than parsed as inspection layers.
func ReadOverlay(path string) ([]byte, error) { return readFile(path, false) }

func anchor(row Row, base string) {
	name, _ := row["name"].(string)
	if filepath.IsAbs(name) || strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") {
		path := name
		if !filepath.IsAbs(path) {
			path = filepath.Join(base, path)
		}
		path = filepath.ToSlash(filepath.Clean(path))
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		row["name"] = (&url.URL{Scheme: "file", Path: path}).String()
	}
	if row["group"] == true {
		list, _ := row["config"].([]any)
		for _, v := range list {
			if child, ok := v.(Row); ok {
				anchor(child, base)
			}
		}
	}
}

func fileLayer(path string) (Layer, error) {
	raw, err := readFile(path, false)
	if err != nil {
		return Layer{}, invalid
	}
	rows, err := profile.LayerRows(raw)
	if err != nil {
		return Layer{}, invalid
	}
	for _, r := range rows {
		// A name on a patch asserts identity. Only new plugin paths are rebased.
		entries, _ := r["insert"].([]any)
		for _, v := range entries {
			if child, ok := v.(Row); ok {
				anchor(child, filepath.Dir(path))
			}
		}
	}
	return Layer{path, rows}, nil
}

// OverlayPaths is also used by real task startup. Later layers override earlier
// layers. Explicit paths are never optional, even if a CLI option was repeated.
func OverlayPaths(dir, home string, files []string, defaults bool) ([]string, error) {
	if defaults {
		return nil, nil
	}
	var paths []string
	for _, base := range []string{dir, home} {
		path := filepath.Join(base, profile.PatchFile)
		info, e := os.Lstat(path)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil || !info.Mode().IsRegular() {
			return nil, invalid
		}
		paths = append(paths, path)
	}
	for _, file := range files {
		path, e := filepath.Abs(file)
		if e != nil || strings.ContainsFunc(path, unicode.IsControl) {
			return nil, invalid
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func bundleLayer(dir, name string) (Layer, error) {
	layer := Layer{Label: name}
	if profiles.ShippedBundle(name) {
		data, e := profiles.Catalog.ReadFile("catalog/" + strings.TrimPrefix(name, prefix) + ".yml")
		if e != nil {
			return Layer{}, e
		}
		layer.Patches, e = profile.LayerRows(data)
		return layer, e
	}
	files, e := plugin.BundleFiles(dir, name, os.Getenv("DSH_LESSON_INSTALL_ANCHOR"))
	if e != nil {
		return Layer{}, invalid
	}
	for _, path := range files {
		doc, e := fileLayer(path)
		if e != nil {
			return Layer{}, e
		}
		layer.Patches = append(layer.Patches, doc.Patches...)
	}
	return layer, nil
}

func (s Selection) Layers(home string, r Request) (layers []Layer, skipped []string, err error) {
	for _, name := range s.Bundles {
		layer, e := bundleLayer(s.Dir, name)
		if e != nil {
			if profiles.ShippedBundle(name) {
				return nil, nil, invalid
			}
			skipped = append(skipped, name)
			continue
		}
		layers = append(layers, layer)
	}
	paths, e := OverlayPaths(s.Dir, home, r.Patches, r.Mode == Defaults)
	if e != nil {
		return nil, nil, e
	}
	for _, path := range paths {
		layer, e := fileLayer(path)
		if e != nil {
			return nil, nil, e
		}
		layers = append(layers, layer)
	}
	return layers, skipped, nil
}
