package learn

// SnapshotTool 缩小到只允许修改已有文件工具的布尔开关。
// 返回独立副本，调用者可以稍后改动输入，启动用的值不能跟着变。
func SnapshotTool(row map[string]any) (map[string]bool, bool) {
	if len(row) != 2 || row["id"] != "tool-fs" {
		return nil, false
	}
	raw, ok := row["config"].(map[string]any)
	if !ok {
		return nil, false
	}
	copyOf := make(map[string]bool)
	for key, value := range raw {
		switch key {
		case "read", "write":
			flag, valid := value.(bool)
			if !valid {
				return nil, false
			}
			copyOf[key] = flag
		default:
			return nil, false
		}
	}
	return copyOf, true
}
