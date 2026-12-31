package learn

// HostSources 按安装目录、配置目录的顺序查清单。
// lookup 的第一个值表示找到了包，第二个值才表示包有补丁声明。
func HostSources(roots []string, lookup func(string) (found, bundle bool)) (string, bool) {
	for _, root := range roots {
		found, bundle := lookup(root)
		if found {
			return root, bundle
		}
	}
	return "", false
}
