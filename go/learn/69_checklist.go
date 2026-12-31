package learn

import "strings"

type Todo struct{ Task, Status string }

// The caller has checked field types. Use a fresh slice until the whole
// proposal can replace the old list. Failed proposals keep the old view.
func ReplaceList(old, proposal []Todo, parallel bool) ([]Todo, bool) {
	next := make([]Todo, 0, len(proposal))
	seen := map[string]bool{}
	active := 0
	for _, item := range proposal {
		line := strings.TrimSpace(item.Task)
		if line == "" || seen[line] {
			return old, false
		}
		seen[line] = true
		if item.Status == "in_progress" {
			active++
		}
		next = append(next, Todo{line, item.Status})
	}
	if !parallel && active > 1 {
		return old, false
	}
	return next, true
}
