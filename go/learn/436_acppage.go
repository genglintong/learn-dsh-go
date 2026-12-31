package learn

import (
	"slices"
	"strings"
)

type CounterRow struct {
	Created       int
	ID            string
	Active, Child bool
}

func DeskPage(saved []CounterRow, after *CounterRow, size int) ([]string, *CounterRow) {
	if size <= 0 {
		return nil, nil
	}
	order := func(a, b CounterRow) int {
		if a.Created > b.Created {
			return -1
		}
		if a.Created < b.Created {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	}
	rows := slices.Clone(saved)
	slices.SortFunc(rows, order)
	var last CounterRow
	var out []string
	for _, r := range rows {
		if r.Active || r.Child || after != nil && order(r, *after) <= 0 {
			continue
		}
		if len(out) == size {
			return out, &last
		}
		out = append(out, r.ID)
		last = r
	}
	return out, nil
}
