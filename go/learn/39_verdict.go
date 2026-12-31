package learn

import "strings"

// Choice is already decoded. Exit 2 and the legacy "block" are equivalent.
type HookVerdict struct{ Choice, Reason, Hint string }
type HookReport struct {
	Action string
	Reason string
	Hints  []string
}

// MergeReviews models the two ranks that can demand action. "pass" and
// "allow" both let the next policy decide; neither grants new authority.
func MergeReviews(inputs []HookVerdict) HookReport {
	var rank int
	var reasons, hints []string
	for _, out := range inputs {
		if out.Hint != "" {
			hints = append(hints, out.Hint)
		}
		next := 0
		switch out.Choice {
		case "ask":
			next = 1
		case "deny", "block":
			next = 2
		}
		if next == 0 || next < rank {
			continue
		}
		if next > rank {
			rank = next
			reasons = nil
		}
		if out.Reason != "" {
			reasons = append(reasons, out.Reason)
		}
	}
	return HookReport{[]string{"pass", "ask", "deny"}[rank], strings.Join(reasons, "\n\n"), hints}
}
