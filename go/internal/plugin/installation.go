package plugin

import (
	"os"
	"path/filepath"
)

type bundleRoot struct{ modules, boundary string }

// An installed CLI can be inside pnpm's virtual store. Walk from its
// manifest up to the outermost node_modules in this installation. A loose
// host manifest grants just its own node_modules, never a parent project.
func installationRoots(anchor string) ([]bundleRoot, error) {
	if anchor == "" {
		return nil, nil
	}
	if !filepath.IsAbs(anchor) || filepath.Base(anchor) != "package.json" {
		return nil, ErrManifest
	}
	resolved, e := filepath.EvalSymlinks(anchor)
	if e != nil {
		return nil, ErrManifest
	}
	if st, err := os.Stat(resolved); err != nil || !st.Mode().IsRegular() {
		return nil, ErrManifest
	}
	app := filepath.Dir(resolved)
	boundary := app
	for d := app; d != filepath.Dir(d); d = filepath.Dir(d) {
		if filepath.Base(d) == "node_modules" {
			boundary = d
		}
	}
	var roots []bundleRoot
	for d := app; ; d = filepath.Dir(d) {
		if filepath.Base(d) == "node_modules" {
			// The previous level already considered the child's node_modules.
			if d == boundary {
				roots = append(roots, bundleRoot{d, boundary})
			}
		} else {
			roots = append(roots, bundleRoot{filepath.Join(d, "node_modules"), boundary})
		}
		if d == boundary {
			break
		}
	}
	return roots, nil
}
