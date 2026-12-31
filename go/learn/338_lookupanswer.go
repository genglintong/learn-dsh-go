package learn

func LastAnswer(replies []string) (string, bool) {
	if len(replies) == 0 {
		return "", false
	}
	last := replies[len(replies)-1]
	return last, last != ""
}
