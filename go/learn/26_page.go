package learn

import "io/fs"

// Page holds the original line numbers. Its byte budget counts the returned
// text and intervening newlines. Number labels belong to the renderer.
type Page struct {
	First, Next, Bytes int
	Capped             bool
	Lines              []string
}

// ReadPage consumes already decoded and individually shortened lines.
// Next is zero at EOF. Next == First means the first line did not fit.
func ReadPage(lines []string, offset, limit, budget int) (Page, error) {
	if offset < 1 || limit < 1 || budget < 1 {
		return Page{}, fs.ErrInvalid
	}
	if offset > len(lines) && offset != 1 {
		return Page{}, fs.ErrNotExist
	}
	p := Page{First: offset}
	for _, line := range lines[offset-1:] {
		if len(p.Lines) == limit {
			break
		}
		cost := len(line)
		if len(p.Lines) > 0 {
			cost++
		}
		if cost > budget-p.Bytes {
			p.Capped = true
			break
		}
		p.Lines = append(p.Lines, line)
		p.Bytes += cost
	}
	next := offset + len(p.Lines)
	if next <= len(lines) {
		p.Next = next
	}
	return p, nil
}
