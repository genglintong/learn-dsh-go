package learn

import "sync"

// Each child holds a pointer to the same board. A successful store makes
// the new revision visible. A failed store cannot produce an OK receipt.
type SharedDesk struct {
	mu      sync.Mutex
	Current Ticket
	Store   func(Ticket) error
}

func (d *SharedDesk) Take(who string, expected int) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	next, code := ClaimTicket(d.Current, expected, who)
	if code != "OK" {
		return code
	}
	if err := d.Store(next); err != nil {
		return "UNCONFIRMED"
	}
	d.Current = next
	return "OK"
}
