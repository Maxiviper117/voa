package unified

import (
	"github.com/Maxiviper117/voa/ui"
	"testing"
)

func TestSceneMailboxRoundTrip(t *testing.T) {
	m := &Mailbox{}
	s := ui.Scene{Revision: 1, Root: ui.SceneNode{Key: "root", Kind: "box", Children: []ui.SceneNode{{Key: "child", Kind: "text", Label: "old"}}}}
	if e := m.Publish(s); e != nil {
		t.Fatal(e)
	}
	s.Root.Children[0].Label = "mutated"
	got, ok, e := m.After(0)
	if e != nil || !ok || got.Root.Children[0].Label != "old" {
		t.Fatal(got, e)
	}
	got.Root.Children[0].Label = "corrupt"
	again, _, _ := m.After(0)
	if again.Root.Children[0].Label != "old" {
		t.Fatal("aliased snapshot")
	}
	if e = m.Publish(s); e == nil {
		t.Fatal("stale publish accepted")
	}
}
func TestQueueExplicitBackpressure(t *testing.T) {
	q := NewQueue(1)
	if !q.Offer(Event{Kind: "text"}) || q.Offer(Event{Kind: "text"}) {
		t.Fatal("overflow contract")
	}
	a := <-q.Events()
	if a.Seq != 1 || !q.Offer(Event{}) {
		t.Fatal(a)
	}
	b := <-q.Events()
	if b.Seq != 2 {
		t.Fatal("sequence skipped")
	}
}
