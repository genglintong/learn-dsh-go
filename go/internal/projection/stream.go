package projection

import (
	"sync"
	"time"
)

// A stream is attached to one materialized timeline. Only committed events
// enter Observe. A timer belongs to the first dirty event in a new batch.
type Stream struct {
	mu     sync.Mutex
	owner  *Cache
	header Header
	rows   Rows
	next   int
	dirty  int
	timer  *time.Timer
	epoch  uint64
	closed bool
	last   error
}

func (c *Cache) Track(h Header, events []Event) (*Stream, error) {
	rows, _, e := c.Hydrate(h, events)
	if e != nil {
		return nil, e
	}
	stream := &Stream{owner: c, header: h, rows: rows, next: len(events)}
	stream.flushLocked()
	return stream, nil
}
func (s *Stream) Observe(e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if e.Seq != s.next {
		s.stopLocked(ErrGap)
		return
	}
	for _, def := range s.owner.registry {
		row := s.rows[def.Key]
		value, err := def.Apply(row.Value, e)
		if err != nil {
			s.stopLocked(err)
			return
		}
		s.rows[def.Key] = Row{def.Version, e.Seq, value}
	}
	s.next++
	s.dirty++
	if e.Type == "turn/end" || s.dirty >= s.owner.config.Every {
		s.flushLocked()
	} else if s.timer == nil {
		epoch := s.epoch
		s.timer = time.AfterFunc(s.owner.config.Interval, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if !s.closed && epoch == s.epoch {
				s.flushLocked()
			}
		})
	}
}
func (s *Stream) cleanLocked() {
	s.dirty = 0
	s.epoch++
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}
func (s *Stream) flushLocked() {
	s.cleanLocked()
	s.last = s.owner.Save(s.header.ID, Record{s.header.identity(), s.rows})
}
func (s *Stream) stopLocked(err error) {
	s.cleanLocked()
	s.last = err
	s.closed = true
}
func (s *Stream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.flushLocked()
		s.closed = true
	}
	return s.last
}
