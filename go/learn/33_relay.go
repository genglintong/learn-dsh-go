package learn

// The session holds a mutex across these three operations.
type RelayInbox struct{ Pending []string }

func (in *RelayInbox) EnqueueRelay(id string, persist func(start int, id string) error, wake func()) error {
	if err := persist(len(in.Pending), id); err != nil {
		return err
	}
	in.Pending = append(in.Pending, id)
	wake()
	return nil
}
