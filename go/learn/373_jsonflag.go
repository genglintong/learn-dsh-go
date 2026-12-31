package learn

func WantsJSON(args []string) bool {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
			return false
		case "--json":
			return true
		case "--session-id", "--permission-mode", "--approval-policy", "--add-dir", "--patch":
			i++
		}
	}
	return false
}
