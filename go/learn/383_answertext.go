package learn

type VisibleBlock struct{ Kind, Text string }

func VisibleAnswer(messages [][]VisibleBlock) string {
	answer := ""
	for _, blocks := range messages {
		text := ""
		for _, b := range blocks {
			if b.Kind == "text" {
				text += b.Text
			}
		}
		if text != "" {
			answer = text
		}
	}
	return answer
}
