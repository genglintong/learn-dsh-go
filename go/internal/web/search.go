package web

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"dsh-lesson/harness"
)

type Source struct {
	URL       string `json:"url"`
	Title     string `json:"title,omitempty"`
	Snippet   string `json:"snippet,omitempty"`
	Published string `json:"publishedAt,omitempty"`
	Summary   string `json:"-"`
}
type Result struct {
	Sources   []Source
	Truncated bool
}

func parseQueries(raw []any, limit int) ([]string, *Error) {
	if len(raw) == 0 {
		return nil, fail("INVALID_ARGS", "queries must contain at least one query")
	}
	if len(raw) > limit {
		noun := "queries"
		if limit == 1 {
			noun = "query"
		}
		return nil, fail("INVALID_ARGS", "queries must contain at most %d %s", limit, noun)
	}
	seen := map[string]bool{}
	var queries []string
	for _, value := range raw {
		q, ok := value.(string)
		if !ok || strings.TrimSpace(q) == "" {
			return nil, fail("INVALID_ARGS", "each query must be a non-empty string")
		}
		if !seen[q] {
			queries = append(queries, q)
			seen[q] = true
		}
	}
	return queries, nil
}

// Search the batch in parallel. Only the receiving goroutine decides
// which failure wins. Every sibling must be accounted for before return.
func (s *Service) searchAll(ctx context.Context, provider string, queries []string, question string) (Result, *Error) {
	batch, cancel := context.WithCancel(ctx)
	defer cancel()
	type reply struct {
		index  int
		result Result
		err    *Error
	}
	done := make(chan reply, len(queries))
	for index, q := range queries {
		go func() {
			var result Result
			var err *Error
			if provider == NativeSearch {
				result, err = s.nativeSearch(batch, q)
			} else {
				result, err = s.apiSearch(batch, q, question)
			}
			if len(result.Sources) > s.Results {
				result.Sources = result.Sources[:s.Results]
				result.Truncated = true
			}
			done <- reply{index, result, err}
		}()
	}
	results := make([]Result, len(queries))
	var first *Error
	for range queries {
		r := <-done
		if first == nil && r.err != nil {
			first = r.err
			cancel()
		}
		results[r.index] = r.result
	}
	if first != nil {
		return Result{}, first
	}
	if len(results) == 1 {
		return results[0], nil
	}
	return mergeResults(results, s.Results), nil
}

// Interleave rank first, query second. Hitting the cap alone does not
// establish truncation. Another distinct URL does.
func mergeResults(results []Result, limit int) Result {
	merged := Result{Sources: []Source{}}
	ranks := 0
	for _, r := range results {
		ranks = max(ranks, len(r.Sources))
		merged.Truncated = merged.Truncated || r.Truncated
	}
	seen := map[string]bool{}
	for rank := 0; rank < ranks; rank++ {
		for _, r := range results {
			if rank >= len(r.Sources) {
				continue
			}
			source := r.Sources[rank]
			if seen[source.URL] {
				continue
			}
			if len(merged.Sources) == limit {
				merged.Truncated = true
				return merged
			}
			seen[source.URL] = true
			merged.Sources = append(merged.Sources, source)
		}
	}
	return merged
}

func excerpt(source Source, limit int) string {
	summary := strings.Join(strings.Fields(source.Summary), " ")
	if summary == "" {
		return source.Snippet
	}
	if units(summary) <= limit {
		return summary
	}
	prefix, _ := clip(summary, limit-1)
	return prefix + "…"
}
func renderSearch(r Result, limit int) harness.ToolOutput {
	parts := []string{notice}
	if len(r.Sources) == 0 {
		parts = append(parts, "No results found.")
	} else {
		lines := []string{"Sources:"}
		for _, source := range r.Sources {
			label := source.Title
			if label == "" {
				label = source.URL
				if u, err := url.Parse(source.URL); err == nil && u.Hostname() != "" {
					label = u.Hostname()
				}
			}
			var detail []string
			if text := excerpt(source, limit); text != "" {
				detail = append(detail, text)
			}
			if source.Published != "" {
				detail = append(detail, "("+source.Published+")")
			}
			line := "- [" + label + "](" + source.URL + ")"
			if len(detail) > 0 {
				line += " — " + strings.Join(detail, " ")
			}
			lines = append(lines, line)
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	if r.Truncated {
		parts = append(parts, fmt.Sprintf("(Showing the first %d sources. Refine the query for more.)", len(r.Sources)))
	}
	parts = append(parts, "Cite the relevant URLs above as markdown links in your answer.")
	return harness.ToolOutput{Text: strings.Join(parts, "\n\n"), Meta: map[string]any{"sources": r.Sources, "truncated": r.Truncated}}
}
