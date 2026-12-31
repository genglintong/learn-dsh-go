package search

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"dsh-lesson/harness"
)

type Line struct {
	Number int    `json:"lineNumber"`
	Text   string `json:"line"`
}
type File struct {
	Path    string `json:"path"`
	Matches []Line `json:"matches"`
}
type Match struct {
	Path string
	Line
}

// Keep relative output (including an explicit ./) intact. Only rewrite
// absolute names underneath cwd. The admission check runs before launch.
func Display(path, cwd string) string {
	if !filepath.IsAbs(path) {
		return path
	}
	if short, err := filepath.Rel(cwd, path); err == nil && filepath.IsLocal(short) {
		return short
	}
	return path
}

func parseMatch(data string) (Match, bool, string) {
	var record struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	var match Match
	if err := json.Unmarshal([]byte(data), &record); err != nil {
		return match, false, "a line is not JSON"
	}
	if strings.TrimSpace(data) == "null" {
		return match, false, "a record is not an object"
	}
	if record.Type != "match" {
		return match, false, ""
	}
	var value struct {
		Path struct {
			Text *string `json:"text"`
		} `json:"path"`
		Number *int                           `json:"line_number"`
		Lines  *struct{ Text, Bytes *string } `json:"lines"`
	}
	if len(record.Data) == 0 || string(record.Data) == "null" || json.Unmarshal(record.Data, &value) != nil {
		return match, false, "a match record has no data"
	}
	if value.Path.Text == nil {
		return match, false, "a match record has no path text"
	}
	if value.Number == nil {
		return match, false, "a match record has no line number"
	}
	if value.Lines == nil {
		return match, false, "a match record has no line content"
	}
	match.Path, match.Number = *value.Path.Text, *value.Number
	switch {
	case value.Lines.Text != nil:
		line := *value.Lines.Text
		if strings.HasSuffix(line, "\n") {
			line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		}
		match.Text = line
	case value.Lines.Bytes != nil:
		match.Text = "(line is not valid UTF-8)"
	default:
		return Match{}, false, "a match record has neither line text nor bytes"
	}
	return match, true, ""
}

func Preview(line string, limit int) string {
	if len(line) <= limit {
		return line
	}
	for limit > 0 && !utf8.RuneStart(line[limit]) {
		limit--
	}
	return line[:limit] + " (line truncated)"
}

// Reunite records by file without sorting parallel results. Preserve the
// order in which each file first appeared and each of its lines arrived.
func Group(matches []Match) []File {
	files := []File{}
	indices := map[string]int{}
	for _, m := range matches {
		index, ok := indices[m.Path]
		if !ok {
			index = len(files)
			indices[m.Path] = index
			files = append(files, File{Path: m.Path})
		}
		f := &files[index]
		f.Matches = append(f.Matches, m.Line)
	}
	return files
}

func grepBody(files []File) string {
	var b strings.Builder
	for i, f := range files {
		if i != 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(f.Path)
		for _, line := range f.Matches {
			fmt.Fprintf(&b, "\nLine %d: %s", line.Number, line.Text)
		}
	}
	return b.String()
}

func jsonSize(v any) int {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	// JSON.stringify keeps U+2028/U+2029 as three bytes. encoding/json
	// escapes each as six even with EscapeHTML off. Count each real JSON
	// escape once so a literal backslash followed by u2028 stays literal.
	data := b.Bytes()
	n := len(data) - 1
	for i := 0; i+1 < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		if data[i+1] == 'u' && i+6 <= len(data) {
			switch string(data[i+2 : i+6]) {
			case "2028", "2029":
				n -= 3
			}
		}
		i++
	}
	return n
}

// A soft card budget, independent of the model-facing page. Add complete
// groups, always keep the first, and include the JSON punctuation in the cost.
func metadata[T any](kind, key string, items []T, cut bool, total, limit int) map[string]any {
	meta := map[string]any{"shape": kind, key: items, "truncated": cut, "total": total}
	if jsonSize(meta) <= limit {
		return meta
	}
	meta["truncated"] = true
	meta[key] = items[:0]
	used, kept := jsonSize(meta), 0
	for i, item := range items {
		if i > 0 {
			used++
		}
		used += jsonSize(item)
		if i > 0 && used > limit {
			break
		}
		kept++
	}
	meta[key] = items[:kept]
	return meta
}

func (c Config) grep(raw, cwd string) harness.ToolOutput {
	all := []Match{}
	count := 0
	for record := range strings.SplitSeq(raw, "\n") {
		if record == "" {
			continue
		}
		m, ok, issue := parseMatch(record)
		if issue != "" {
			return failure("SEARCH_FAILED", "grep received malformed ripgrep --json output ("+issue+")")
		}
		if !ok {
			continue
		}
		count++
		if c.SaveResults || count <= c.Matches {
			m.Path = Display(m.Path, cwd)
			m.Text = Preview(m.Text, c.LineBytes)
			all = append(all, m)
		}
	}
	kept := all[:min(len(all), c.Matches)]
	files := Group(kept)
	cut := len(kept) < count
	text := "No matches found"
	if count > 0 {
		header := fmt.Sprintf("Found %d matches", count)
		if count == 1 {
			header = "Found 1 match"
		}
		if cut {
			header = fmt.Sprintf("Found %d of %d matches", len(kept), count)
		}
		text = header + "\n\n" + grepBody(files)
	}
	out := harness.ToolOutput{Text: text, Meta: metadata("matches", "files", files, cut, count, c.MetaBytes)}
	if cut {
		out.Text += "\n\n(The complete result could not be saved; narrow pattern, path, or include to see more.)"
		if c.SaveResults {
			out.Page = &harness.ToolPage{
				Name: "grep-results.txt",
				Full: func() string { return fmt.Sprintf("Found %d matches\n\n", count) + grepBody(Group(all)) },
				WithLocator: func(path, hint string) string {
					return text + "\n\n(Full grep result stored at: " + path + ". " + hint + ")"
				},
			}
		}
	}
	return out
}
