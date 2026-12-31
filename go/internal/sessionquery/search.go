package sessionquery

import (
	"context"

	"encoding/json"
	"sort"
	"strings"
	"unicode"
)

const startMark = "\uFDD0"
const endMark = "\uFDD1"

func sanitize(s string) string {
	return strings.NewReplacer(startMark, "�", endMark, "�", "\x00", "�").Replace(s)
}
func Quote(query string) string { return "\"" + strings.ReplaceAll(query, "\"", "\"\"") + "\"" }

// Snippet counts code points, tracks the first mark after whitespace folding
// and budgets each visible ellipsis as one character.
func Snippet(marked string, budget int) string {
	var chars []rune
	hit := -1
	for _, r := range marked {
		switch r {
		case '\uFDD0':
			if hit < 0 {
				hit = len(chars)
			}
		case '\uFDD1':
		default:
			if unicode.IsSpace(r) {
				if len(chars) > 0 && chars[len(chars)-1] != ' ' {
					chars = append(chars, ' ')
				}
			} else {
				chars = append(chars, r)
			}
		}
	}
	if len(chars) > 0 && chars[len(chars)-1] == ' ' {
		chars = chars[:len(chars)-1]
	}
	if len(chars) <= budget {
		return string(chars)
	}
	if budget <= 0 {
		return ""
	}
	if budget == 1 {
		return "…"
	}
	hit = min(max(0, hit), len(chars)-1)
	start := max(0, hit-budget/3)
	prefix, suffix := "", "…"
	width := budget - 1
	if start > 0 {
		prefix = "…"
		width--
	}
	if width < 1 {
		start = hit
		suffix = ""
		width++
	} else if hit >= start+width {
		start = hit - width + 1
	}
	end := min(len(chars), start+width)
	if end == len(chars) && suffix != "" {
		suffix = ""
		width++
		start = max(0, end-width)
	}
	return prefix + string(chars[start:min(len(chars), start+width)]) + suffix
}

type request struct {
	within           bool
	term, id         string
	sessions, events Filters
	limit            int
	key              string
}

func normalizeRequest(method string, p Object, c Config) (request, error) {
	r := request{within: method == "searchEvents", term: normalize(str(p["query"])), limit: c.DefaultLimit}
	var err error
	if r.within {
		if _, ok := p["sessionId"].(string); !ok {
			return r, invalid
		}
		r.id = str(p["sessionId"])
		r.events, err = filterSet(p["filters"], eventScope)
	} else {
		if r.sessions, err = filterSet(p["sessionFilters"], sessionScope); err == nil {
			r.events, err = filterSet(p["eventFilters"], eventScope)
		}
	}
	if err != nil {
		return r, err
	}
	if !Fits(r.within, r.sessions, r.events) {
		return r, invalid
	}
	if r.term == "" || strings.ContainsRune(r.term, 0) {
		return r, Failure("INVALID_QUERY")
	}
	r.term = sanitize(r.term)
	if raw := p["limit"]; raw != nil {
		r.limit = integer(raw)
	}
	if r.limit < 1 || r.limit > c.MaxLimit {
		return r, Failure("INVALID_LIMIT")
	}
	data, _ := json.Marshal([]any{method, r.id, r.term, r.limit, r.sessions, r.events})
	r.key = digest(data)
	return r, nil
}
func rank(hits []candidate, group bool) []candidate {
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.size != b.size {
			return a.size < b.size
		}
		if a.time != b.time {
			return a.time > b.time
		}
		if a.id != b.id {
			return a.id < b.id
		}
		return a.seq > b.seq
	})
	if !group {
		return hits
	}
	out := hits[:0]
	seen := map[string]bool{}
	for _, v := range hits {
		if !seen[v.id] {
			seen[v.id] = true
			out = append(out, v)
		}
	}
	return out
}
func (s *Service) search(ctx context.Context, c Corpus, method string, p Object) (Object, error) {
	r, err := normalizeRequest(method, p, s.config)
	if err != nil {
		return nil, err
	}
	if err = s.ready(ctx); err != nil {
		return nil, err
	}
	db := s.index
	if err = db.reconcile(ctx, c); err != nil {
		return nil, err
	}
	result := Object{}
	version := db.epoch
	if r.within {
		if c[r.id] == nil {
			return nil, missing
		}
		header := copyObject(c[r.id].Header)
		delete(header, "origin")
		result["session"] = header
		version = db.version[r.id]
	}
	offset := 0
	if cursor, ok := p["cursor"]; ok {
		offset, err = db.pageOffset(str(cursor), r.key, version)
		if err != nil {
			return nil, err
		}
	}
	hits, err := db.find(ctx, c, r, s.config.Snippet)
	if err != nil {
		return nil, err
	}
	hits = rank(hits, !r.within)
	items := []Object{}
	end := min(len(hits), offset+r.limit)
	for _, v := range hits[min(offset, end):end] {
		if r.within {
			items = append(items, v.hit)
			continue
		}
		row := c[v.id].record()
		delete(row, "formatStatus")
		header := copyObject(c[v.id].Header)
		delete(header, "origin")
		row["header"] = header
		row["bestMatch"] = v.hit
		items = append(items, row)
	}
	result["items"] = items
	if end < len(hits) {
		result["nextCursor"] = db.cursor(r.key, version, end)
	}
	return result, nil
}
