package fixtures

import "github.com/Maxiviper117/voa/unified"

import (
	"github.com/Maxiviper117/voa/ui"
	"testing"
)

func TestKeyedSceneAndOldEvents(t *testing.T) {
	m := &unified.Mailbox{}
	a := newSceneDriver(m)
	defer a.Close()
	if e := a.Publish(); e != nil {
		t.Fatal(e)
	}
	r := a.Revision
	ref := a.ref(3)
	ok, _ := a.Handle(unified.Event{Seq: 1, Revision: r, Kind: "focus", Target: ref})
	if !ok {
		t.Fatal("focus")
	}
	tok := a.FocusToken
	old := a.Revision
	before, _, _ := m.After(0)
	tree, e := ui.MountScene(before.Root, nil)
	if e != nil {
		t.Fatal(e)
	}
	a.Move(3, 5)
	after, _, _ := m.After(0)
	newTree, e := ui.MountScene(after.Root, tree)
	if e != nil {
		t.Fatal(e)
	}
	if newTree.Nodes["task:3:1"] != tree.Nodes["task:3:1"] {
		t.Fatal("row identity lost")
	}
	ok, _ = a.Handle(unified.Event{Seq: 2, Revision: old, Kind: "toggle", Target: ref})
	if !ok || !a.Board.Rows[3].Done.Peek() || a.Board.Rows[4].Done.Peek() {
		t.Fatal("old click wrong target")
	}
	a.Handle(unified.Event{Seq: 3, Revision: a.Revision, Kind: "focus", Target: a.ref(4)})
	if ok, _ := a.Handle(unified.Event{Seq: 4, Revision: old, Kind: "text", Target: ref, FocusToken: tok, Text: "wrong"}); ok {
		t.Fatal("stale focus accepted")
	}
	a.Recreate(3)
	if ok, _ := a.Handle(unified.Event{Seq: 5, Revision: old, Kind: "toggle", Target: ref}); ok {
		t.Fatal("old generation accepted")
	}
	if ok, _ := a.Handle(unified.Event{Seq: 5, Revision: a.Revision, Kind: "toggle", Target: a.ref(3)}); ok {
		t.Fatal("duplicate accepted")
	}
}
