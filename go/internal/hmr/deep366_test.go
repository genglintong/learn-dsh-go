package hmr

import (
	"path/filepath"
	"testing"
)

func TestDeep366Borders(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "shop")
	inside := filepath.Join(root, "src")
	for _, base := range []string{dir, root, inside, root + "2"} {
		write(t, filepath.Join(base, "package.json"), "{}", 5000)
	}
	same(t, PackageManifests(filepath.Join(inside, "lib", "entry.mjs"), []string{root}), []string{filepath.Join(inside, "package.json"), filepath.Join(root, "package.json")})
	same(t, len(PackageManifests(filepath.Join(root+"2", "entry.mjs"), []string{root})), 0)
}
