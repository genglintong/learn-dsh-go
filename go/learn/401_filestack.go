package learn

// WalkFiles 用邻接表模拟 include 文件。记录实际访问次序，每条分支独立，
// 失败时记为不完整，同时保留其他分支的可用结果。
func WalkFiles(files map[string][]string, root string) ([]string, bool) {
	ancestors := map[string]bool{}
	var visited []string
	complete := true
	var walk func(string)
	walk = func(file string) {
		children, present := files[file]
		if !present || ancestors[file] {
			complete = false
			return
		}
		ancestors[file] = true
		defer delete(ancestors, file)
		visited = append(visited, file)
		for _, child := range children {
			walk(child)
		}
	}
	walk(root)
	return visited, complete
}
