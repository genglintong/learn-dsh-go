package learn

import (
	"path/filepath"
	"strings"
)

// AnchorLocal 在改变工作目录前锁定路径的含义。调用者提供绝对 cwd。
func AnchorLocal(arg, cwd string) string {
	prefix, body := "", arg
	for _, tag := range []string{"file:", "link:"} {
		if path, ok := strings.CutPrefix(arg, tag); ok {
			prefix, body = tag, path
			break
		}
	}
	first, _, _ := strings.Cut(strings.ReplaceAll(body, "\\", "/"), "/")
	if first != "." && first != ".." {
		return arg
	}
	return prefix + filepath.Join(cwd, body)
}
