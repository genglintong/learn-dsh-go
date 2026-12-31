package learn

func QuotePowerScript(body string) string {
	var buf []rune
	for _, ch := range body {
		switch ch {
		case '\r':
			continue
		case '\n':
			buf = append(buf, '`', 'n')
		case '\x1b':
			buf = append(buf, '`', 'e')
		case '$', '"', '`':
			buf = append(buf, '`', ch)
		default:
			buf = append(buf, ch)
		}
	}
	return string(buf)
}
