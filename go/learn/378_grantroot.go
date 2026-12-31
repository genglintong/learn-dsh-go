package learn

import (
	"path"
	"strings"
)

// GrantedFile 只演示已知物理目录之间的路径归属。真实文件操作还必须打开并核对目录。
func GrantedFile(cwd, name string, extra []string) (string, bool) {
	if !path.IsAbs(cwd) || name == "" {
		return "", false
	}
	named := path.IsAbs(name)
	for _, part := range strings.Split(name, "/") {
		if part == ".." && named {
			return "", false
		}
		if part != "" && part != "." && part != ".." {
			named = true
		}
	}
	absolute := path.Clean(name)
	if !path.IsAbs(name) {
		absolute = path.Join(cwd, name)
	}
	roots := append([]string{cwd}, extra...)
	for _, root := range roots {
		if path.IsAbs(root) && strings.HasPrefix(absolute, strings.TrimSuffix(root, "/")+"/") {
			return root, true
		}
	}
	return "", false
}
