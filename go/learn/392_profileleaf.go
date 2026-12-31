package learn

import (
	"strings"
	"unicode"
)

// ProfileLeaf 检查可移植的单段名字。文件类型和链接在打开目录时另查。
func ProfileLeaf(name string) bool {
	switch strings.ToLower(name) {
	case "", ".", "..", "node_modules", "desktop":
		return false
	}
	if strings.ContainsAny(name, "/\\") {
		return false
	}
	return !strings.ContainsFunc(name, unicode.IsControl)
}
