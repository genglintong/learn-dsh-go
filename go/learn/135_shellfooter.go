package learn

func ReadPowerFooter(line string) (int, bool) {
	n, digits := 0, 0
	padding := false
	for _, ch := range line {
		switch {
		case ch == '\n':
			return n, digits > 0
		case ch == ' ' && digits > 0:
			padding = true
		case ch >= '0' && ch <= '9' && !padding:
			n = n*10 + int(ch-'0')
			if n > 255 {
				return 0, false
			}
			digits++
		default:
			return 0, false
		}
	}
	return 0, false
}
