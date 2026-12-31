package learn

func PowerOutput(text string, limit, exit int, timedOut bool) (string, bool) {
	units := 0
	for i, ch := range text {
		units++
		if ch > 0xffff {
			units++
		}
		if units > limit {
			text = text[:i] + "…"
			break
		}
	}
	if timedOut {
		return text + " · timeout", true
	}
	if exit != 0 {
		return text + " · failed", false
	}
	return text, false
}
