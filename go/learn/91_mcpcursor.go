package learn

import "slices"

type MCPPage struct {
	Cursor, Next string
	Items        []string
	Failed       bool
}

func GatherPages(start string, pages []MCPPage) ([]string, bool) {
	var all, previous []string
	cursor := start
	for i, page := range pages {
		if i >= 64 || page.Failed || page.Cursor != cursor {
			return nil, false
		}
		if i > 0 && page.Next == cursor && slices.Equal(page.Items, previous) {
			return all, true
		}
		all = append(all, page.Items...)
		if page.Next == "" {
			return all, true
		}
		cursor, previous = page.Next, page.Items
	}
	return nil, false
}
