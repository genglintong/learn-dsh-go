package learn

import "path"

// SchemaDefault 只读受信任声明中的单字段标记，示例路径统一用斜线。
// 调用者遇到 ok=false 时保留原对象，不插入默认值。
func SchemaDefault(marker map[string]string, home, cwd string) (string, bool) {
	if len(marker) != 1 {
		return "", false
	}
	switch marker["$dshDefault"] {
	case "cwd":
		return cwd, true
	case "office":
		return path.Join(home, "office-kit", "outputs"), true
	}
	return "", false
}
