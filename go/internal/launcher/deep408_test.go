package launcher

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDeep408ManageInit(t *testing.T) {
	for name, want := range map[string][]string{
		"headless":    {prefix + "base", prefix + "headless"},
		"sdk-minimal": {prefix + "sdk-minimal"},
		"shop":        {prefix + "base"},
	} {
		dir := t.TempDir()
		patch, root := filepath.Join(dir, "cordis.patch.yml"), filepath.Join(dir, "cordis.yml")
		if os.WriteFile(patch, []byte("["), 0600) != nil || os.WriteFile(root, []byte("old"), 0600) != nil {
			t.Fatal("准备旧文件失败")
		}
		if ensurePluginProfile(dir, name) != nil {
			t.Fatal("即使补丁损坏也应该能初始化管理入口")
		}
		file := filepath.Join(dir, "package.json")
		raw, e := os.ReadFile(file)
		var v struct {
			Private bool
			DSH     struct{ Profile struct{ Bundles []string } }
		}
		if e != nil || json.Unmarshal(raw, &v) != nil || !v.Private || !slices.Equal(want, v.DSH.Profile.Bundles) {
			t.Fatal("内置模板和自定义模板的起点不能混用")
		}
		if os.WriteFile(file, []byte("{\"custom\":true}"), 0600) != nil || ensurePluginProfile(dir, name) != nil {
			t.Fatal("管理已有配置失败")
		}
		for path, value := range map[string]string{patch: "[", root: "old", file: "{\"custom\":true}"} {
			got, e := os.ReadFile(path)
			if e != nil || string(got) != value {
				t.Error("管理操作重置了用户文件")
			}
		}
	}
}
