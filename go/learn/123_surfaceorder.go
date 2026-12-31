package learn

import "slices"

func ReplaceSpan(view []int, first, last, next int, sources []int) ([]int, bool) {
	lo, hi := slices.Index(view, first), slices.Index(view, last)
	if lo < 0 || hi < lo {
		return nil, false
	}
	for _, id := range view[lo : hi+1] {
		if !slices.Contains(sources, id) {
			return nil, false
		}
	}
	return slices.Replace(slices.Clone(view), lo, hi+1, next), true
}
