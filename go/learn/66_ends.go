package learn

import "unicode/utf8"

type Bookends struct {
	Head, Tail string
	Missing    int
}

// For a short worked example, grow each end a rune at a time. The real
// tool uses the inverse price to avoid rescanning long text.
func KeepEnds(text string, budget int) Bookends {
	var out Bookends
	for len(text) > 0 {
		_, n := utf8.DecodeRuneInString(text)
		next := out.Head + text[:n]
		if MeasureText(next).Tokens > (budget+1)/2 {
			break
		}
		out.Head = next
		text = text[n:]
	}
	for len(text) > 0 {
		_, n := utf8.DecodeLastRuneInString(text)
		edge := len(text) - n
		next := text[edge:] + out.Tail
		if MeasureText(next).Tokens > budget/2 {
			break
		}
		out.Tail = next
		text = text[:edge]
	}
	out.Missing = len(text)
	return out
}
