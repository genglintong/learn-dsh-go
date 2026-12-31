package learn

// 从一个文件出发，每个依赖只入队一次。
func dependenciesOf(root string, imports map[string][]string) []string {
	queue := []string{root}
	seen := map[string]bool{root: true}
	for i := 0; i < len(queue); i++ {
		for _, dep := range imports[queue[i]] {
			if !seen[dep] {
				seen[dep] = true
				queue = append(queue, dep)
			}
		}
	}
	return queue
}

// 图中只保留本地依赖。从改动入口可达，还要沿依赖走得回来。
func LinkedCycle(changed string, imports map[string][]string) []string {
	reachable := dependenciesOf(changed, imports)
	reverse := map[string][]string{}
	for _, from := range reachable {
		for _, to := range imports[from] {
			reverse[to] = append(reverse[to], from)
		}
	}
	return dependenciesOf(changed, reverse)
}
