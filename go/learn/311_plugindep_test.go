package learn

import (
	"path/filepath"
	"testing"
)

func Test311Restore(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "profile")
	local := "link:" + filepath.Join(root, "fruit")
	if SavedDependency(dir, "box", "box", "link:../fruit") != local {
		t.Fatal("由配置目录定位")
	}
	if SavedDependency(dir, "shop", "box", "link:../fruit") != "shop@"+local {
		t.Fatal("保留别名")
	}
	if SavedDependency(dir, "box", "box", "^1") != "box@^1" {
		t.Fatal("注册表版本")
	}
}
