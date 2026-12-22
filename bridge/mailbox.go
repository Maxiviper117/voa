package bridge

import "sync/atomic"

type Phase uint8

const (
	Ready Phase = iota
	Busy
	Recovered
)

type Snapshot struct {
	Revision   uint64
	Generation uint64
	Phase      Phase
	Playing    bool
}

// Mailbox stores one immutable full snapshot. It never blocks the render loop.
// Publish takes a value (no external references), so the publisher can't mutate it.
type Mailbox struct{ latest atomic.Pointer[Snapshot] }

func (m *Mailbox) Publish(s Snapshot) bool {
	if s.Revision == 0 {
		return false
	}
	for {
		current := m.latest.Load()
		if current != nil && (s.Revision <= current.Revision || s.Generation < current.Generation) {
			return false
		}
		copy := s
		if m.latest.CompareAndSwap(current, &copy) {
			return true
		}
	}
}
func (m *Mailbox) After(revision uint64) (Snapshot, bool) {
	s := m.latest.Load()
	if s == nil || s.Revision <= revision {
		return Snapshot{}, false
	}
	return *s, true
}

type Cursor struct{ Current Snapshot }

func (c *Cursor) Apply(s Snapshot) (accepted, newGeneration bool) {
	if s.Revision <= c.Current.Revision || s.Generation < c.Current.Generation {
		return false, false
	}
	fresh := s.Generation > c.Current.Generation
	c.Current = s
	return true, fresh
}
