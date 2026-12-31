package launcher

import (
	"path/filepath"
	"testing"
)

func TestDeep392Path(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"", "..", ".", "shop/../price", "shop\\price", "node_modules", "DESKTOP", "a\nb"} {
		if path, err := profilePath(home, name); err == nil || path != "" {
			t.Error("不可把非法或保留的名称解释成可用路径")
		}
	}
	for _, name := range []string{"shop", "shop.test", "报价"} {
		path, err := profilePath(home, name)
		if err != nil || path != filepath.Join(home, "profiles", name) {
			t.Error("合法名称应落到 profiles 的直接子目录中")
		}
	}
}
