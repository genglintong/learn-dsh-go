package learn

type Shown struct{ Text, Image string }

func GroupOutput(items []Shown) []string {
	var chunks []string
	line := ""
	flush := func() {
		if line != "" {
			chunks = append(chunks, line)
			line = ""
		}
	}
	for _, b := range items {
		if b.Image != "" {
			flush()
			chunks = append(chunks, "["+b.Image+"]")
			continue
		}
		line += b.Text
	}
	flush()
	return chunks
}
