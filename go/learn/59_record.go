package learn

import (
	"encoding/json"
	"strings"
)

type SearchHit struct {
	Path   string
	Number int
	Text   string
}

// Decode one newline-delimited JSON record. A non-match is a normal skip.
// The status disambiguates a skipped row from a damaged stream.
func DecodeHit(raw string) (SearchHit, string) {
	var r struct {
		Type string
		Data struct {
			Path  struct{ Text *string }
			Line  *int `json:"line_number"`
			Lines struct{ Text, Bytes *string }
		}
	}
	if json.Unmarshal([]byte(raw), &r) != nil || r.Type == "" {
		return SearchHit{}, "invalid"
	}
	if r.Type != "match" {
		return SearchHit{}, "skip"
	}
	v := r.Data
	if v.Path.Text == nil || v.Line == nil {
		return SearchHit{}, "invalid"
	}
	hit := SearchHit{Path: *v.Path.Text, Number: *v.Line}
	switch {
	case v.Lines.Text != nil:
		hit.Text = *v.Lines.Text
		if strings.HasSuffix(hit.Text, "\n") {
			hit.Text = strings.TrimSuffix(strings.TrimSuffix(hit.Text, "\n"), "\r")
		}
	case v.Lines.Bytes != nil:
		hit.Text = "(line is not valid UTF-8)"
	default:
		return SearchHit{}, "invalid"
	}
	return hit, "keep"
}
