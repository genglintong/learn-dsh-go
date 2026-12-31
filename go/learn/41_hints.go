package learn

import "slices"

// A review may contribute several text blocks but they belong to a single
// user message. Even a failed tool can have a committed, visible result.
func PublishBatch(order []string, hints map[string][]string, commit func(string) error, enqueue func([]string) error) error {
	var pending [][]string
	var failure error
	for _, id := range order {
		if failure = commit(id); failure != nil {
			break
		}
		if blocks := hints[id]; len(blocks) > 0 {
			pending = append(pending, slices.Clone(blocks))
		}
	}
	for _, blocks := range pending {
		if err := enqueue(blocks); err != nil {
			return err
		}
	}
	return failure
}
