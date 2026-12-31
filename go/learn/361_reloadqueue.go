package learn

// 只列出真正进入回调的操作，fail 也占一轮。
func ReloadTurns(queued []string) []string {
	var ran []string
	for _, op := range queued {
		switch op {
		case "nested", "canceled":
			continue
		case "close":
			return ran
		default:
			ran = append(ran, op)
		}
	}
	return ran
}
