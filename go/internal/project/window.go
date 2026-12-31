package project

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"dsh-lesson/harness"
)

type Line struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
}

type Window struct {
	Offset, Total int
	Lines         []Line
	Capped        bool
}

func positive(raw any) (int, bool) {
	switch n := raw.(type) {
	case int:
		return n, n >= 1
	case float64:
		return int(n), n >= 1 && n <= 9007199254740991 && math.Trunc(n) == n && float64(int(n)) == n
	default:
		return 0, false
	}
}

// BuildWindow counts the entire stream, even after its output is full. The
// per-line limit counts UTF-16 code units as in String.substring, whereas
// the response budget counts the UTF-8 bytes of displayed text and joins.
func BuildWindow(ctx context.Context, src io.Reader, path string, offset, limit, maxChars, maxBytes int) (Window, error) {
	w := Window{Offset: offset, Lines: []Line{}}
	if offset < 1 || limit < 1 || maxChars < 1 || maxBytes < 1 {
		return Window{}, fs.ErrInvalid
	}
	r := bufio.NewReaderSize(src, 32<<10)
	var line strings.Builder
	var used, units, scanned int
	var hasChars, over, cr bool
	wants := func() bool { return !w.Capped && w.Total+1 >= offset && len(w.Lines) < limit }
	keep := func(ch rune) {
		if over {
			return
		}
		width := 1
		if ch > 0xffff {
			width = 2
		}
		if units+width > maxChars {
			if units < maxChars {
				line.WriteRune(utf8.RuneError)
			}
			over = true
			return
		}
		units += width
		line.WriteRune(ch)
	}
	flush := func() {
		selected := wants()
		w.Total++
		if !selected {
			return
		}
		if over {
			fmt.Fprintf(&line, "... (line truncated to %d chars)", maxChars)
		}
		cost := line.Len()
		if len(w.Lines) > 0 {
			cost++
		}
		if cost > maxBytes-used {
			w.Capped = true
		} else {
			used += cost
			w.Lines = append(w.Lines, Line{Number: w.Total, Text: line.String()})
		}
		line.Reset()
		units, over = 0, false
	}
	for {
		if err := ctx.Err(); err != nil {
			return Window{}, err
		}
		ch, n, err := r.ReadRune()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Window{}, err
		}
		if n == 1 && ch == utf8.RuneError {
			return Window{}, filesystemError{"FS_NOT_TEXT", fmt.Sprintf("cannot read \"%s\": invalid UTF-8 text", path)}
		}
		if ch == 0 && scanned < 8192 {
			return Window{}, filesystemError{"FS_NOT_TEXT", fmt.Sprintf("cannot read \"%s\": binary file", path)}
		}
		scanned += n
		if ch == '\ufeff' && scanned == n {
			continue
		}
		if ch == '\n' {
			flush()
			hasChars, cr = false, false
			continue
		}
		hasChars = true
		if wants() {
			// Delay CR until the next rune distinguishes CRLF from an interior CR.
			if cr {
				keep('\r')
			}
			cr = ch == '\r'
			if !cr {
				keep(ch)
			}
		}
	}
	if hasChars {
		flush()
	}
	if offset > w.Total && !(w.Total == 0 && offset == 1) {
		return Window{}, filesystemError{"FS_NOT_FOUND", fmt.Sprintf("offset %d is out of range for \"%s\" (%d lines)", offset, path, w.Total)}
	}
	return w, nil
}

func envelope(path, text string) string {
	return "<path>" + path + "</path>\n<type>file</type>\n<content>\n" + text + "\n</content>"
}

func (w Window) Text(path string) string {
	var b strings.Builder
	for _, line := range w.Lines {
		fmt.Fprintf(&b, "%d: %s\n", line.Number, line.Text)
	}
	if len(w.Lines) != 0 {
		b.WriteByte('\n')
	}
	end := w.Offset - 1 + len(w.Lines)
	switch {
	case w.Capped:
		fmt.Fprintf(&b, "(Output capped. Showing lines %d-%d. Use offset=%d to continue.)", w.Offset, end, end+1)
	case end < w.Total:
		fmt.Fprintf(&b, "(Showing lines %d-%d of %d. Use offset=%d to continue.)", w.Offset, end, w.Total, end+1)
	default:
		fmt.Fprintf(&b, "(End of file - total %d lines)", w.Total)
	}
	return envelope(path, b.String())
}

func (s Session) read(ctx context.Context, name string, args map[string]any) harness.ToolOutput {
	offset, limit := 1, s.Config.ReadLimit
	var valid bool
	if raw, ok := args["offset"]; ok {
		if offset, valid = positive(raw); !valid {
			return invalid("offset must be a positive integer")
		}
	}
	if raw, ok := args["limit"]; ok {
		if limit, valid = positive(raw); !valid {
			return invalid("limit must be a positive integer")
		}
		if limit > s.Config.ReadLimit {
			return invalid(fmt.Sprintf("limit must be less than or equal to %d", s.Config.ReadLimit))
		}
	}
	access := s.Current()
	if s.ArchiveDir != nil {
		if dir := s.ArchiveDir(name); dir != "" {
			access = Access{CWD: dir, ReadOnly: true}
		}
	}
	s.Store.mu.RLock()
	defer s.Store.mu.RUnlock()
	t, err := resolve(access, name, false)
	if err != nil {
		return fileFailure(err, "read", "")
	}
	defer t.root.Close()
	if t.info == nil {
		if s.Observed != nil {
			s.Observed.set(t.path, nil)
		}
		return fileFailure(fs.ErrNotExist, "read", t.path)
	}
	if !t.info.Mode().IsRegular() {
		return irregular("read", t.path)
	}
	f, err := t.openChecked()
	if err != nil {
		return fileFailure(err, "read", t.path)
	}
	defer f.Close()
	var src io.Reader = f
	if t.info.Size() < int64(min(10<<20, s.Config.StreamMinSize)) {
		// Even when a small file grows while open, the buffered path stays bounded.
		data, err := io.ReadAll(io.LimitReader(f, t.info.Size()+1))
		if err != nil {
			return fileFailure(err, "read", t.path)
		}
		src = io.MultiReader(bytes.NewReader(data), f)
	}
	w, err := BuildWindow(ctx, src, t.path, offset, limit, s.Config.MaxLineLength, s.Config.MaxBytes)
	if err != nil {
		return fileFailure(err, "read", t.path)
	}
	if s.Observed != nil {
		s.Observed.set(t.path, t.info)
	}
	meta := map[string]any{"path": t.path, "offset": w.Offset, "lines": w.Lines, "totalLines": w.Total}
	if lang := readLanguage(t.path); lang != "" {
		meta["lang"] = lang
	}
	return harness.ToolOutput{Text: w.Text(t.path), Meta: meta}
}

func irregular(verb, path string) harness.ToolOutput {
	return fail("FS_NOT_REGULAR_FILE", fmt.Sprintf("cannot %s \"%s\": not a regular file", verb, path))
}
func (t target) openChecked() (*os.File, error) {
	f, err := t.root.Open(t.name)
	if err != nil {
		return nil, err
	}
	current, err := f.Stat()
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(t.info, current) {
		f.Close()
		return nil, fs.ErrPermission
	}
	return f, nil
}
func readLanguage(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	return readLanguages[ext]
}
