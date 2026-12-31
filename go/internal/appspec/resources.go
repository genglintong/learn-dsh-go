package appspec

import (
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

//go:embed resources.json
var resourceJSON []byte

var resources = sync.OnceValue(func() map[string]map[string]string {
	var data map[string]map[string]string
	if err := json.Unmarshal(resourceJSON, &data); err != nil {
		panic(err)
	}
	return data
})

// ResourceDirectory unpacks only the named, static assets on first load.
// The base must outlive an SDK client: a restored skill message can still
// reference its files. Never overwrite an existing edit or follow a link.
func ResourceDirectory(home, name string) (string, error) {
	files := resources()[name]
	if len(files) == 0 || home == "" {
		return "", errors.New("unknown bundled skill")
	}
	base := filepath.Join(home, "bundled-skills")
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() {
		return "", errors.New("invalid skill directory")
	}
	dir := filepath.Join(base, name+"-841f76d3c519")
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		temp, err := os.MkdirTemp(base, ".skill-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(temp)
		for key, body := range files {
			if !filepath.IsLocal(key) {
				return "", errors.New("invalid resource path")
			}
			dst := filepath.Join(temp, key)
			if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
				return "", err
			}
			if err := os.WriteFile(dst, []byte(body), 0600); err != nil {
				return "", err
			}
		}
		if err := os.Rename(temp, dir); err == nil {
			return dir, nil
		}
	}
	// Another process can win publication. Reuse it only if intact.
	parent, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	path := filepath.Join(parent, filepath.Base(dir))
	for key, want := range files {
		file := filepath.Join(path, key)
		real, e := filepath.EvalSymlinks(file)
		if e != nil || real != file {
			return "", errors.New("unexpected skill asset path")
		}
		info, e := os.Lstat(file)
		if e != nil || !info.Mode().IsRegular() || info.Size() != int64(len(want)) {
			return "", errors.New("unexpected skill asset")
		}
		b, e := os.ReadFile(file)
		if e != nil || string(b) != want {
			return "", errors.New("changed skill asset")
		}
	}
	return dir, nil
}
