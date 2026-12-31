package learn

// BoundAction 模拟一步模型请求时保存的工具定义。
// 定义身份来自指针。替换同名工具后，旧的一步不能获得新实现的权限。
type BoundAction struct {
	Run func() string
}

func CallOffered(name string, offered, current map[string]*BoundAction) (string, bool) {
	admitted := offered[name]
	if admitted == nil || current[name] != admitted || admitted.Run == nil {
		return "UNKNOWN_TOOL", false
	}
	return admitted.Run(), true
}
