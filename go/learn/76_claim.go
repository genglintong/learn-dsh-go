package learn

// Ticket is the copy visible at the instant of a claim.
type Ticket struct {
	Revision int
	Owner    string
	State    string
	Blocked  bool
}

// Call under the shared board's lock. Return the prior snapshot unchanged
// on refusal so a second contender cannot overwrite the winner.
func ClaimTicket(current Ticket, expected int, who string) (Ticket, string) {
	if expected != current.Revision {
		return current, "STALE"
	}
	if current.State == "deleted" {
		return current, "DELETED"
	}
	if current.Owner != "" && current.Owner != who {
		return current, "OWNED"
	}
	if current.State != "pending" || current.Blocked {
		return current, "BLOCKED"
	}
	current.Owner, current.State = who, "in_progress"
	current.Revision++
	return current, "OK"
}
