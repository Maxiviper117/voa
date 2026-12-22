package bridge

import (
	"sync"
	"testing"
)

func TestLatestSnapshotAndImmutability(t *testing.T) {
	m := &Mailbox{}
	s := Snapshot{Revision: 1, Generation: 1, Phase: Busy, Playing: true}
	if !m.Publish(s) {
		t.Fatal("initial publish")
	}
	s.Phase = Ready
	got, ok := m.After(0)
	if !ok || got.Phase != Busy {
		t.Fatal("mutability")
	}
	if m.Publish(Snapshot{Revision: 1, Generation: 1}) {
		t.Fatal("stale revision")
	}
	if m.Publish(Snapshot{Revision: 2, Generation: 0}) {
		t.Fatal("stale generation")
	}
	if !m.Publish(Snapshot{Revision: 3, Generation: 1, Phase: Recovered, Playing: true}) {
		t.Fatal("new snapshot")
	}
	if _, ok := m.After(3); ok {
		t.Fatal("duplicate read")
	}
	c := Cursor{}
	_, fresh := c.Apply(got)
	if !fresh {
		t.Fatal("start")
	}
	snap, _ := m.After(1)
	accepted, fresh := c.Apply(snap)
	if !accepted || fresh {
		t.Fatal("status restart")
	}
	if ok, _ := c.Apply(got); ok {
		t.Fatal("stale render command")
	}
}
func TestConcurrency(t *testing.T) {
	m := &Mailbox{}
	var wg sync.WaitGroup
	for i := uint64(1); i <= 100; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); m.Publish(Snapshot{Revision: i, Generation: i}) }()
	}
	wg.Wait()
	s, ok := m.After(0)
	if !ok || s.Revision != 100 {
		t.Fatal(s)
	}
}
