package learn

import "strings"

// A WorkArea is advisory. No lock is acquired.
type WorkArea struct {
	ID, Status string
	Paths      []string
}

func RiskyWriters(self WorkArea, others []WorkArea) []string {
	var names []string
	if self.Status != "pending" && self.Status != "in_progress" {
		return names
	}
nextTask:
	for _, other := range others {
		if other.ID == self.ID || other.Status != "in_progress" {
			continue
		}
		for _, a := range self.Paths {
			for _, b := range other.Paths {
				if a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/") {
					names = append(names, other.ID)
					continue nextTask
				}
			}
		}
	}
	return names
}
