package learn

// change 表示写入，done 表示当前刷新已返回。
func DirtyPasses(events []string) int {
	count := 0
	running, dirty := false, false
	for _, e := range events {
		switch e {
		case "change":
			if running {
				dirty = true
			} else {
				running = true
				count++
			}
		case "done":
			if dirty {
				dirty = false
				count++
			} else {
				running = false
			}
		case "close":
			return count
		}
	}
	return count
}
