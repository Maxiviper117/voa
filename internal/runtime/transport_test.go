package runtime

import (
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestMailboxNotifiesOnlyCommittedRevisions(t *testing.T) {
	var m Mailbox
	var notifications []uint64
	rev := uint64(0)
	m.SetNotifier(func() {
		s, ok, err := m.After(rev)
		if !ok || err != nil {
			t.Fatal("wake before visibility", s, ok, err)
		}
		rev = s.Revision
		notifications = append(notifications, rev)
	})
	if m.Pending(0) {
		t.Fatal("initial mailbox nonempty")
	}
	one, err := m.Stage(scene.Scene{Revision: 1})
	if err != nil {
		t.Fatal(err)
	}
	if m.Pending(0) || len(notifications) != 0 {
		t.Fatal("staged revision leaked")
	}
	two, err := m.Stage(scene.Scene{Revision: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err = two(); err != nil {
		t.Fatal(err)
	}
	if err = one(); err == nil {
		t.Fatal("stale stage committed")
	}
	for i := uint64(3); i <= 100; i++ {
		if err = m.Publish(scene.Scene{Revision: i}); err != nil {
			t.Fatal(err)
		}
	}
	if len(notifications) != 99 || !m.Pending(99) || m.Pending(100) {
		t.Fatal("incorrect readiness")
	}
	s, ok, err := m.After(0)
	if err != nil || !ok || s.Revision != 100 {
		t.Fatal("lost latest", s, ok, err)
	}
}

func TestMailboxConcurrentPendingAndAfter(t *testing.T) {
	var m Mailbox
	done := make(chan error, 1)
	go func() {
		for i := uint64(1); i <= 1000; i++ {
			if err := m.Publish(scene.Scene{Revision: i}); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	var seen uint64
	for seen < 1000 {
		if m.Pending(seen) {
			s, ok, err := m.After(seen)
			if err != nil || !ok || s.Revision <= seen {
				t.Fatal(s, ok, err)
			}
			seen = s.Revision
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
