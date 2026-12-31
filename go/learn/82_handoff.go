package learn

// CommandEnd decides what to do with one existing process. The second
// result is the original handle, only when ownership moves to the caller.
func CommandEnd(id, why string, running, tracked bool) (action, handle string) {
	if !running {
		return "collect", ""
	}
	if why == "cancel" {
		return "cancel", ""
	}
	if why == "timeout" && tracked && id != "" {
		return "detach", id
	}
	return "kill", ""
}
