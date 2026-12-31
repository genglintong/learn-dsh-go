package learn

import "errors"

var (
	ErrNoMember    = errors.New("NOT_RESUMABLE")
	ErrNoAuthority = errors.New("UNAUTHORIZED")
	ErrNoSeat      = errors.New("ACTIVATION_LIMIT_REACHED")
)

// StoredChild combines the few header and descriptor fields this exercise needs.
// The disk reader in cmd/dsh also checks the lease, format, label and depth.
type StoredChild struct {
	ID, Parent, Mode, Provider string
	CreatedAt                  int64
}

type DeliveryPlan struct {
	ID     string
	Resume bool
}

// RouteFollowup decides where a message from the root goes. Opening an
// arbitrary path from the model would give it the authority of the host.
func (r Roster) RouteFollowup(address string, read func(string) (StoredChild, error)) (DeliveryPlan, error) {
	if address == "lead" {
		return DeliveryPlan{}, ErrNoAuthority
	}
	for _, member := range r.Catalog {
		if member.Name != address && member.ID != address {
			continue
		}
		if member.ID == r.RootID || member.ID == "" {
			return DeliveryPlan{}, ErrNoAuthority
		}
		if _, live := r.Live[member.ID]; live {
			return DeliveryPlan{ID: member.ID}, nil
		}
		if len(r.Live) >= r.Limit {
			return DeliveryPlan{}, ErrNoSeat
		}
		saved, err := read(member.ID)
		if err != nil || saved.ID != member.ID || saved.Parent != r.RootID || saved.CreatedAt != member.CreatedAt ||
			saved.Mode != "continuable" || saved.Provider != "spawn" {
			return DeliveryPlan{}, ErrNoMember
		}
		return DeliveryPlan{ID: member.ID, Resume: true}, nil
	}
	return DeliveryPlan{}, ErrNoMember
}
