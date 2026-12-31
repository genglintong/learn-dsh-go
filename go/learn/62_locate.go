package learn

// This is the learner's decision rule for a repair task, not a hidden
// requirement to call search before every edit.
type FileReceipt struct {
	Tool, Path, Version string
	OK                  bool
}

// Which action still lacks evidence? An error supplies no positive receipt.
func RepairAction(path, current string, results []FileReceipt) string {
	located := false
	observed := ""
	for _, r := range results {
		if !r.OK || r.Path != path {
			continue
		}
		switch r.Tool {
		case "grep":
			located = true
		case "read":
			observed = r.Version
		}
	}
	if observed != "" {
		if observed == current {
			return "edit"
		}
		return "reread"
	}
	if located {
		return "read"
	}
	return "grep"
}
