package learn

func SeenChunks(blocks []string, from int) []string {
	end := 0
	var out []string
	for _, block := range blocks {
		end += len(block)
		if block != "" && end > from {
			out = append(out, block)
		}
	}
	return out
}
