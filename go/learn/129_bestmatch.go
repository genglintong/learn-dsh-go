package learn

import (
	"cmp"
	"slices"
)

type MatchRow struct {
	ID                      string
	Count, Runes, Time, Seq int
}

func BestDocuments(rows []MatchRow) []MatchRow {
	out := slices.Clone(rows)
	slices.SortFunc(out, func(a, b MatchRow) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Runes, b.Runes), cmp.Compare(b.Time, a.Time), cmp.Compare(a.ID, b.ID), cmp.Compare(b.Seq, a.Seq))
	})
	seen := map[string]bool{}
	best := out[:0]
	for _, hit := range out {
		if seen[hit.ID] {
			continue
		}
		seen[hit.ID] = true
		best = append(best, hit)
	}
	return best
}
