package learn

import (
	"errors"
	"slices"
)

type TailRepair struct {
	Requeue    []string
	History    []string
	Unrecorded []string
}

// InspectCut considers one interrupted step. Filter out runtime context
// first. recorded contains only user/message IDs from this claim.
func InspectCut(claimed []string, opened bool, recorded []string) (TailRepair, error) {
	if !opened {
		if len(recorded) != 0 {
			return TailRepair{}, errors.New("input before step")
		}
		return TailRepair{Requeue: slices.Clone(claimed)}, nil
	}
	if len(recorded) > len(claimed) || !slices.Equal(recorded, claimed[:len(recorded)]) {
		return TailRepair{}, errors.New("unexpected input order")
	}
	return TailRepair{History: slices.Clone(recorded), Unrecorded: slices.Clone(claimed[len(recorded):])}, nil
}
