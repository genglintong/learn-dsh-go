package learn

func ResultFence(body string) int {
	size, run := 3, 0
	for _, r := range body {
		if r != '`' {
			run = 0
			continue
		}
		run++
		if run >= size {
			size = run + 1
		}
	}
	return size
}
