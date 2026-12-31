package learn

// Input is already whitespace-normalized. hit is a code-point offset.
func MarkedExcerpt(text string, hit, budget int) string {
	chars := []rune(text)
	if budget <= 0 {
		return ""
	}
	if len(chars) <= budget {
		return text
	}
	if budget == 1 {
		return "…"
	}
	hit = min(max(hit, 0), len(chars)-1)
	start := max(0, hit-budget/3)
	left, right := "", "…"
	size := budget - 1
	if start > 0 {
		left = "…"
		size--
	}
	if size == 0 {
		return left + string(chars[hit])
	}
	if hit >= start+size {
		start = hit - size + 1
	}
	if start+size >= len(chars) {
		right = ""
		size++
		start = len(chars) - size
	}
	return left + string(chars[start:start+size]) + right
}
