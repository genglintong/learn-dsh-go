package learn

func CommandStage(host, failed, enqueued, idle bool) string {
	if host {
		return "receipt"
	}
	if failed {
		return "error"
	}
	if enqueued && !idle {
		return "wait"
	}
	return "completed"
}
