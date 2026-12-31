package learn

func DrainWrites(inputs []string) int {
	closed, unknown := false, false
	attempts := 0
	for _, input := range inputs {
		if input == "close" {
			closed = true
			continue
		}
		if closed || unknown {
			continue
		}
		attempts++
		if input == "unknown" {
			unknown = true
		}
	}
	return attempts
}
