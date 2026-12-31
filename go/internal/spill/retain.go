package spill

import (
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// A picture is indivisible. The SDK supplies its route-specific price and
// a textual retrieval hint; the reference stays in the SDK, not this store.
type Picture struct {
	Index, Tokens int
	Link          string
}
type Block struct {
	Text  string
	Image *Picture
}
type Retained struct {
	Head, Tail                  []Block
	OmittedBytes, OmittedImages int
}

func Price(b Block) int {
	if b.Image != nil {
		return b.Image.Tokens
	}
	units := 0
	for _, r := range b.Text {
		units += max(1, utf16.RuneLen(r))
	}
	return 4 + (units+3)/4
}

// Under the fixed four-code-unit estimator we can invert the price instead
// of repeatedly slicing and repricing candidates. Always cut at rune edges.
func FitText(text string, budget int, tail bool) string {
	if budget <= 4 {
		return ""
	}
	if budget-4 >= (len(text)+3)/4 {
		return text
	}
	remaining := (budget - 4) * 4
	n := 0
	for n < len(text) {
		var r rune
		var size int
		if tail {
			r, size = utf8.DecodeLastRuneInString(text[:len(text)-n])
		} else {
			r, size = utf8.DecodeRuneInString(text[n:])
		}
		remaining -= max(1, utf16.RuneLen(r))
		if remaining < 0 {
			break
		}
		n += size
	}
	if tail {
		return text[len(text)-n:]
	}
	return text[:n]
}

func amounts(content []Block) (bytes, images int) {
	for _, b := range content {
		if b.Image != nil {
			images++
		} else {
			bytes += len(b.Text)
		}
	}
	return
}

// Each end receives its own allowance. The tail may only visit content
// left after the head, even when both sides land on the same text block.
func Retain(content []Block, budget int) Retained {
	var out Retained
	out.OmittedBytes, out.OmittedImages = amounts(content)
	first, last, headBytes := 0, len(content)-1, 0
	remaining := budget/2 + budget%2
	for first <= last {
		b := content[first]
		cost := Price(b)
		if cost > remaining {
			if b.Image == nil {
				if text := FitText(b.Text, remaining, false); text != "" {
					headBytes = len(text)
					out.Head = append(out.Head, Block{Text: text})
				}
			}
			break
		}
		out.Head = append(out.Head, b)
		remaining -= cost
		first++
	}
	remaining = budget / 2
	for last >= first {
		b := content[last]
		if last == first && b.Image == nil {
			b.Text = b.Text[headBytes:]
		}
		cost := Price(b)
		if cost > remaining {
			if b.Image == nil {
				if text := FitText(b.Text, remaining, true); text != "" {
					out.Tail = append(out.Tail, Block{Text: text})
				}
			}
			break
		}
		out.Tail = append(out.Tail, b)
		remaining -= cost
		last--
	}
	for i, j := 0, len(out.Tail)-1; i < j; i, j = i+1, j-1 {
		out.Tail[i], out.Tail[j] = out.Tail[j], out.Tail[i]
	}
	for _, part := range [][]Block{out.Head, out.Tail} {
		n, pictures := amounts(part)
		out.OmittedBytes -= n
		out.OmittedImages -= pictures
	}
	return out
}

const Gap = "\n\n[...]\n\n"

func Notice(ref Ref, bytes, images int) string {
	extra := ""
	if images > 0 {
		extra = fmt.Sprintf(" Omitted %d images.", images)
	}
	return fmt.Sprintf("(Omitted %d bytes.%s Full formatted result stored at: %s. %s)", bytes, extra, ref.Locator, Hint)
}

func fullText(content []Block) string {
	var all strings.Builder
	for _, b := range content {
		if b.Image != nil {
			all.WriteString(b.Image.Link)
		} else {
			all.WriteString(b.Text)
		}
	}
	return all.String()
}

func Preview(ref Ref, content []Block, cap int) []Block {
	bytes, images := amounts(content)
	longest := Notice(ref, bytes, images)
	if Price(Block{Text: longest}) > cap {
		return nil
	}
	reserved := Price(Block{Text: Gap}) + Price(Block{Text: "\n\n" + longest})
	kept := Retain(content, max(0, cap-reserved))
	footer := Notice(ref, kept.OmittedBytes, kept.OmittedImages)
	if len(kept.Head)+len(kept.Tail) == 0 {
		return []Block{{Text: footer}}
	}
	var result []Block
	add := func(b Block) {
		if n := len(result); n > 0 && result[n-1].Image == nil && b.Image == nil {
			result[n-1].Text += b.Text
			return
		}
		result = append(result, b)
	}
	for _, b := range kept.Head {
		add(b)
	}
	add(Block{Text: Gap})
	for _, b := range kept.Tail {
		add(b)
	}
	add(Block{Text: "\n\n" + footer})
	return result
}

// A nil result means keep the input untouched, including in the narrow
// case where the file was written but the locator cannot fit by itself.
func (s *Store) Bound(owner, tool string, content []Block) []Block {
	if s == nil || !s.Config.Enabled || s.Config.Tokens == nil || tool == "read" {
		return nil
	}
	total := 0
	for _, block := range content {
		if block.Image != nil && (block.Image.Link == "" || block.Image.Tokens < 0) {
			return nil
		}
		total += Price(block)
	}
	cap := *s.Config.Tokens
	if total <= cap {
		return nil
	}
	saved, err := s.Save(owner, tool+".txt", fullText(content))
	if err != nil {
		return nil
	}
	return Preview(saved, content, cap)
}
