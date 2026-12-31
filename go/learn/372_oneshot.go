package learn

func RunWords(args []string) ([]string, bool) {
	if len(args) == 0 {
		return nil, false
	}
	switch args[0] {
	case "headless", "--profile=headless":
		return args[1:], true
	case "--profile":
		if len(args) > 1 && args[1] == "headless" {
			return args[2:], true
		}
	}
	return nil, false
}
