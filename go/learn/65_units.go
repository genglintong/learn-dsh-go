package learn

import "unicode/utf16"

type TextMeasure struct {
	Bytes, Units, Tokens int
}

// Count one block. Two adjacent blocks pay for their own frames.
func MeasureText(text string) TextMeasure {
	units := 0
	for _, r := range text {
		units += utf16.RuneLen(r)
	}
	return TextMeasure{len(text), units, 4 + (units+3)/4}
}
