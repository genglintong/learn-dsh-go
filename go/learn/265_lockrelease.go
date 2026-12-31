package learn

import "sync"

// The owner check belongs to remove. This wrapper limits its lifetime.
func ReleaseTicket(remove func()) func() {
	var once sync.Once
	return func() { once.Do(remove) }
}
