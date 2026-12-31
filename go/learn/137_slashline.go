package learn

func RawSlash(line string) (string, string, bool) {
	if len(line) < 2 || line[0] != '/' {
		return "", "", false
	}
	i := 1
	for ; i < len(line); i++ {
		c := line[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			break
		}
		letter := c >= 'a' && c <= 'z'
		extra := i > 1 && (c >= '0' && c <= '9' || c == '_' || c == '-')
		if !letter && !extra {
			return "", "", false
		}
	}
	if i == 1 {
		return "", "", false
	}
	return line[1:i], line[i:], true
}
