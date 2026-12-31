package learn

func ForgetJob(ids []string, target, status string, visible bool) []string {
	drop := visible && (status == "completed" || status == "failed" || status == "killed")
	var keep []string
	for _, id := range ids {
		if drop && id == target {
			continue
		}
		keep = append(keep, id)
	}
	return keep
}
