package plugin

import (
	"maps"
	"math"
)

type Window struct {
	offset float64
	limit  int
}
type ToolPage struct {
	Entries    []Fields `json:"entries"`
	Total      int      `json:"total"`
	NextOffset *int     `json:"nextOffset"`
}

const InvalidWindow = "offset must be a non-negative integer and limit must be an integer from 1 to 100"

// The wire type is number. Clamp a valid offset against len before converting
// it to an int, so a large JSON number never produces a negative slice index.
func ParseWindow(args Fields) (Window, bool) {
	offset, limit := 0.0, 25.0
	if v, ok := args["offset"]; ok {
		offset, ok = v.(float64)
		if !ok {
			return Window{}, false
		}
	}
	if v, ok := args["limit"]; ok {
		limit, _ = v.(float64)
	}
	if offset < 0 || math.IsInf(offset, 0) || math.Trunc(offset) != offset || limit < 1 || limit > 100 || math.Trunc(limit) != limit {
		return Window{}, false
	}
	return Window{offset, int(limit)}, true
}

func (w Window) Page(rows []Fields) ToolPage {
	total := len(rows)
	start := int(min(w.offset, float64(total)))
	end := start + min(w.limit, total-start)
	page := ToolPage{Entries: []Fields{}, Total: total}
	for _, original := range rows[start:end] {
		row := maps.Clone(original)
		delete(row, "meta")
		if declared, ok := row["rows"].([]any); ok {
			delete(row, "update")
			delete(row, "listedByDefault")
			entries := make([]any, 0, len(declared))
			for _, value := range declared {
				visible := maps.Clone(object(value))
				delete(visible, "meta")
				entries = append(entries, visible)
			}
			row["rows"] = entries
		}
		page.Entries = append(page.Entries, row)
	}
	if end < total {
		page.NextOffset = &end
	}
	return page
}

func (m *Manager) ToolList(bundles bool, window Window) (ToolPage, error) {
	var value any
	var e error
	if bundles {
		value, e = m.ListPublicBundles()
	} else {
		value, e = m.ListPublicPlugins()
	}
	if e != nil {
		return ToolPage{}, e
	}
	rows, e := fieldRows(value)
	if e != nil {
		return ToolPage{}, e
	}
	return window.Page(rows), nil
}
