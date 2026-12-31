package learn

import "strings"

// JobPiece represents one delivery from either pipe. In this small model
// offsets count pieces. The runtime keeps a byte cursor per source.
type JobPiece struct {
	Err  bool
	Text string
}

func ReadDelta(pieces []JobPiece, after int, status string) (string, int) {
	after = max(0, min(after, len(pieces)))
	var out, err strings.Builder
	for _, p := range pieces[after:] {
		if p.Err {
			err.WriteString(p.Text)
		} else {
			out.WriteString(p.Text)
		}
	}
	addLine := func(s string) {
		if out.Len() > 0 && !strings.HasSuffix(out.String(), "\n") {
			out.WriteByte('\n')
		}
		out.WriteString(s)
	}
	if err.Len() > 0 {
		addLine("[stderr]\n" + err.String())
	}
	if out.Len() == 0 {
		out.WriteString("(no new output)")
	}
	addLine("[status: " + status + "]")
	return out.String(), len(pieces)
}
