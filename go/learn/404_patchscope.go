package learn

type PatchBinding struct {
	ID, Name, Ref string
}

// PatchReference 找到最后一个同名 ID 后再检查身份断言。空返回值表示
// 不应用该目标的专用配置约束，通用补丁结构仍须校验。
func PatchReference(rows []PatchBinding, id, assertion string, insert bool) string {
	if insert || id == "" {
		return ""
	}
	for i := len(rows) - 1; i >= 0; i-- {
		current := rows[i]
		if current.ID != id {
			continue
		}
		if current.Name == "" || assertion != "" && assertion != current.Name {
			return ""
		}
		return current.Ref
	}
	return ""
}
