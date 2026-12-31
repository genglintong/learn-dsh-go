package learn

func ImpactedModules(root string, users map[string][]string) []string {
	touched := map[string]bool{root: true}
	queue := []string{root}
	for i := 0; i < len(queue); i++ {
		for _, user := range users[queue[i]] {
			if touched[user] {
				continue
			}
			touched[user] = true
			queue = append(queue, user)
		}
	}
	return queue
}
