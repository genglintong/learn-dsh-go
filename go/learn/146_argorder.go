package learn

import (
	"cmp"
	"slices"
	"strconv"
)

func DisplayKeys(keys []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, key := range keys {
		if !seen[key] {
			out = append(out, key)
			seen[key] = true
		}
	}
	index := func(key string) uint64 {
		value, err := strconv.ParseUint(key, 10, 32)
		if err != nil || strconv.FormatUint(value, 10) != key {
			return 1<<32 - 1
		}
		return value
	}
	slices.SortStableFunc(out, func(a, b string) int { return cmp.Compare(index(a), index(b)) })
	return out
}
