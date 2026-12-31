package plugin

import (
	"path/filepath"
	"testing"
)

func TestDeep311Alias(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "settings")
	local := "link:" + filepath.Join(root, "box")
	same(t, DependencySpec("stock", "link:../box", dir, "stock"), local)
	same(t, DependencySpec("alias", "link:../box", dir, "stock"), "alias@"+local)
	same(t, DependencySpec("stock", "workspace:*", dir, "stock"), "stock@workspace:*")
	same(t, DependencySpec("stock", "npm:fruit@^2", dir, "stock"), "stock@npm:fruit@^2")
}
