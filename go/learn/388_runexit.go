package learn

func RunExit(answer, reason string) (string, int) {
	line := answer + "\n"
	if reason == "completed" {
		return line, 0
	}
	return line, 1
}
