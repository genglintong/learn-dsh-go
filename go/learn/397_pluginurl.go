package learn

import (
	"net/url"
	"path"
	"strings"
)

// PluginURL 练习使用以 / 开头的示例路径。运行时用 filepath 处理主机路径。
func PluginURL(patchFile, name string, insert bool) string {
	if !insert {
		return name
	}
	if !path.IsAbs(name) {
		if !strings.HasPrefix(name, "./") && !strings.HasPrefix(name, "../") {
			return name
		}
		name = path.Join(path.Dir(patchFile), name)
	}
	u := url.URL{Scheme: "file", Path: path.Clean(name)}
	return u.String()
}
