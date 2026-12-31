package plugin

import (
	"testing"
)

func TestDeep370FailurePrefix(t *testing.T) {
	f := sourceDemo(t, "Batch")
	put(t, f.price, "b")
	f.changeFile("activate", true, f.entry, f.price)
	f.expect("start1", "starta", "stop1", "start1")
	f.changeFile("2", false, f.entry, f.price)
	f.expect("start1", "starta", "stop1", "start1", "stop1", "start2", "stopa", "startb")
}
