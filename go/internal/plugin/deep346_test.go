package plugin

import (
	"testing"
)

func TestDeep346CommitPoint(t *testing.T) {
	s := newPackageState()
	defer s.stop()
	for _, stop := range []bool{true, false} {
		c, ok := s.begin(t.Context(), "fruit")
		same(t, ok, true)
		if stop {
			c.cancel()
		}
		e := s.commit(c)
		same(t, e != nil, stop)
		same(t, c.applying, !stop)
		s.end("fruit", c, Change{}, nil)
	}
}
