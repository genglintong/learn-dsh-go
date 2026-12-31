package project

// Independent implementation of the DSH batch patch interface. The original
// grammar credits OpenAI Codex. See THIRD_PARTY.md and licenses/fs-patch.txt.

import (
	"fmt"
	"strings"
	"unicode"
)

type operation struct {
	kind, path, dest string
	line             int
	added            []string
	hunks            []patchHunk
}

type patchHunk struct {
	line      int
	context   string
	old, next []string
	eof       bool
}

const emptyHunk = "Update hunk must contain context, added, or removed lines"

func syntax(line int, reason string) error {
	return filesystemError{"PATCH_SYNTAX", fmt.Sprintf("Invalid patch at line %d: %s", line, reason)}
}

func (op *operation) complete(line int) error {
	if op == nil || op.kind != "update" && op.kind != "move" {
		return nil
	}
	if len(op.hunks) == 0 {
		return syntax(op.line, "Update for '"+op.path+"' requires at least one hunk")
	}
	h := op.hunks[len(op.hunks)-1]
	if len(h.old)+len(h.next) == 0 {
		return syntax(line, emptyHunk)
	}
	return nil
}

func (op *operation) consume(raw string, line int) error {
	text := strings.TrimRightFunc(raw, unicode.IsSpace)
	marker := text == "@@" || strings.HasPrefix(text, "@@ ")
	var h *patchHunk
	if n := len(op.hunks); n > 0 {
		h = &op.hunks[n-1]
	}
	if h != nil && h.eof {
		if text == "" {
			return nil
		}
		if !marker {
			return syntax(line, "Expected '@@' after '*** End of File'")
		}
	}
	if to, ok := strings.CutPrefix(text, "*** Move to: "); ok && h == nil && op.kind == "update" {
		op.kind, op.dest = "move", to
		return nil
	}
	if marker || text == "*** End of File" {
		if h != nil && len(h.old)+len(h.next) == 0 {
			return syntax(line, emptyHunk)
		}
		if marker {
			_, anchor, _ := strings.Cut(text, " ")
			op.hunks = append(op.hunks, patchHunk{line: line, context: anchor})
		} else if h != nil {
			h.eof = true
		}
		return nil
	}
	prefix, body := byte(' '), ""
	if raw != "" {
		prefix, body = raw[0], raw[1:]
	}
	if prefix != ' ' && prefix != '+' && prefix != '-' {
		return syntax(line, "Expected a context (' '), added ('+'), removed ('-') line, or '@@'")
	}
	if h == nil {
		op.hunks = append(op.hunks, patchHunk{line: line})
		h = &op.hunks[0]
	}
	if prefix != '+' {
		h.old = append(h.old, body)
	}
	if prefix != '-' {
		h.next = append(h.next, body)
	}
	return nil
}

// Keep positions in the model's original input even after stripping a
// wrapper. Parsing has no authority to resolve a path or read a file.
func parsePatch(input string) ([]operation, error) {
	if len(input) > maxMutation || strings.Count(input, "\n") > 250000 {
		return nil, tooLarge
	}
	trimmed := strings.TrimLeftFunc(input, unicode.IsSpace)
	first := 1 + strings.Count(input[:len(input)-len(trimmed)], "\n")
	rows := strings.Split(lf(strings.TrimSpace(trimmed)), "\n")
	if len(rows) >= 4 && strings.HasSuffix(rows[len(rows)-1], "EOF") {
		switch rows[0] {
		case "<<EOF", "<<'EOF'", "<<\"EOF\"":
			rows = rows[1 : len(rows)-1]
			first++
		}
	}
	const begin, end = "*** Begin Patch", "*** End Patch"
	if strings.TrimSpace(rows[0]) != begin {
		return nil, syntax(first, "Expected '"+begin+"'")
	}
	if strings.TrimSpace(rows[len(rows)-1]) != end {
		return nil, syntax(first+len(rows)-1, "Expected '"+end+"'")
	}
	var ops []operation
	var op *operation
	ended := false
	for i := 1; i < len(rows); i++ {
		n, raw := first+i, rows[i]
		last := i == len(rows)-1
		if !last {
			raw = strings.TrimSuffix(raw, "\r")
		}
		header := strings.TrimSpace(raw)
		if ended && !last {
			if header != "" {
				return nil, syntax(n, "Unexpected content after '"+end+"'")
			}
			continue
		}
		update := op != nil && (op.kind == "update" || op.kind == "move")
		if update && !last {
			header = strings.TrimRightFunc(raw, unicode.IsSpace)
		}
		var kind, path string
		for _, tok := range []struct{ prefix, kind string }{{"*** Add File: ", "add"}, {"*** Delete File: ", "delete"}, {"*** Update File: ", "update"}} {
			if p, ok := strings.CutPrefix(header, tok.prefix); ok {
				kind, path = tok.kind, p
				break
			}
		}
		switch {
		case header == end || kind != "":
			if err := op.complete(n); err != nil {
				return nil, err
			}
			if header == end {
				ended = true
				continue
			}
			if len(ops) >= 512 {
				return nil, tooLarge
			}
			ops = append(ops, operation{kind: kind, path: path, line: n})
			op = &ops[len(ops)-1]
		case op == nil && strings.HasPrefix(header, "*** Environment ID:"):
			return nil, syntax(n, "Environment ID headers are unsupported; the caller selects the filesystem provider")
		case op != nil && op.kind == "add" && strings.HasPrefix(raw, "+"):
			op.added = append(op.added, raw[1:])
		case update:
			if err := op.consume(raw, n); err != nil {
				return nil, err
			}
		default:
			return nil, syntax(n, "Expected an Add File, Delete File, or Update File header; added content must start with +")
		}
	}
	return ops, nil
}

// UpdatesOnly uses the same parser as execution. A host may bind an
// exercise to one known path without accepting delete, move or add.
func UpdatesOnly(input, path string) bool {
	ops, err := parsePatch(input)
	if err != nil || len(ops) == 0 {
		return false
	}
	for _, op := range ops {
		if op.kind != "update" || op.path != path {
			return false
		}
	}
	return true
}
