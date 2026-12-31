package learn

func LogSuffix(limit int, parts ...string) ([]byte, bool) {
	var data []byte
	clipped := false
	for _, part := range parts {
		data = append(data, part...)
		if len(data) > limit {
			data = data[len(data)-max(0, limit):]
			clipped = true
		}
	}
	return data, clipped
}
