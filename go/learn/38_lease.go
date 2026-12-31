package learn

// Acquire returns a release function only on success. Neither a lock
// file's mere existence nor its modification time says who holds it.
func WithOwnership(acquire func() (func(), error), repair func() error) error {
	release, err := acquire()
	if err != nil {
		return err
	}
	defer release()
	return repair()
}
