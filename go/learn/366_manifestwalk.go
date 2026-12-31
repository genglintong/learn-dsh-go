package learn

import (
	"path"
	"strings"
)

// 路径使用规范的绝对路径，列表从最近的清单开始。
func NearbyManifests(file, root string, exists map[string]bool) []string {
	if !path.IsAbs(file) || !path.IsAbs(root) {
		return nil
	}
	root = path.Clean(root)
	var out []string
	for dir := path.Dir(file); dir == root || strings.HasPrefix(dir, strings.TrimSuffix(root, "/")+"/"); dir = path.Dir(dir) {
		candidate := path.Join(dir, "package.json")
		if exists[candidate] {
			out = append(out, candidate)
		}
		if dir == root {
			break
		}
	}
	return out
}
