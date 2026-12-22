package behavior

import (
	"errors"
	"testing"
)

func TestChangeControlCancelAndObserve(t *testing.T) {
	c := NewChange(1, false, func(v int, d *ChangeDetails) {
		if v < 0 {
			d.Cancel()
		}
	})
	seen := 0
	stop := c.Observe(func(v ValueChange[int]) {
		seen++
		if v.Details.Source != SourceKeyboard {
			t.Fatal(v)
		}
	})
	d := WithSource(SourceKeyboard, "step")
	if got := c.Request(-1, d); got.Status != ChangeCanceled || c.Value() != 1 {
		t.Fatal(got)
	}
	if got := c.Request(2, d); got.Status != ChangeApplied || seen != 1 || c.Value() != 2 {
		t.Fatal(got, seen)
	}
	stop()
	c.Request(3, d)
	if seen != 1 {
		t.Fatal("observer not detached")
	}
	c2 := NewChange(0, true, nil)
	if got := c2.Request(4, d); got.Status != ChangeRequested || c2.Value() != 0 {
		t.Fatal(got)
	}
	c2.Sync(4, d)
	if c2.Value() != 4 {
		t.Fatal("owner not synced")
	}
	run := 0
	if Dispatch(d, func(d *ChangeDetails) { d.Cancel() }, func() { run++ }) || run != 0 {
		t.Fatal("canceled action ran")
	}
	if !Dispatch(d, nil, func() { run++ }) || run != 1 {
		t.Fatal("accepted action missing")
	}
	if !d.KeyboardFocus() || SourceOf("other") != SourceUnknown {
		t.Fatal("source")
	}
}
func TestCommitUndoAndController(t *testing.T) {
	c := NewCommit("a")
	c.Begin("a")
	c.Update("b")
	if v, ok := c.Finish(ChangeDetails{}, func(_ string, d *ChangeDetails) { d.Cancel() }); ok || v != "a" {
		t.Fatal(v, ok)
	}
	c.Begin("a")
	c.Update("b")
	if v, ok := c.Finish(ChangeDetails{}, nil); !ok || v != "b" {
		t.Fatal(v, ok)
	}
	c.Begin("b")
	c.Update("c")
	if c.Cancel() != "b" {
		t.Fatal("cancel")
	}
	u := NewUndoStack(0, 3)
	u.Record(1)
	u.Record(2)
	u.Record(3)
	if v, _ := u.Undo(); v != 2 {
		t.Fatal(v)
	}
	if v, _ := u.Undo(); v != 1 {
		t.Fatal(v)
	}
	if _, ok := u.Undo(); ok {
		t.Fatal("limit")
	}
	u.Record(5)
	if _, ok := u.Redo(); ok {
		t.Fatal("redo branch")
	}
	var ctl Controller[string]
	detach1 := ctl.Attach("first")
	detach2 := ctl.Attach("second")
	detach1()
	if v, ok := ctl.Get(); !ok || v != "second" {
		t.Fatal(v, ok)
	}
	detach2()
	if _, ok := ctl.Get(); ok {
		t.Fatal("detach")
	}
}
func TestStageConflictAndRestore(t *testing.T) {
	a, b := 1, 2
	s, err := StageChanges(StageChange[int]{func() int { return a }, func(v int) { a = v }, 3}, StageChange[int]{func() int { return b }, func(v int) { b = v }, 4})
	if err != nil || a != 3 || b != 4 {
		t.Fatal(a, b, err)
	}
	b = 5
	if !errors.Is(s.Restore(), ErrStageConflict) || a != 3 || b != 5 {
		t.Fatal("must not overwrite divergent state")
	}
	b = 4
	if s.Restore() != nil || a != 1 || b != 2 {
		t.Fatal(a, b)
	}
}

func TestObserveHistoryUndoSource(t *testing.T) {
	p := NewChange("a", false, nil)
	q := NewChange("b", false, nil)
	o := NewChangeObserver[string]()
	da := o.Attach("p", p)
	db := o.Attach("q", q)
	defer da()
	defer db()
	h := NewHistory[string]()
	stop := o.Observe("", func(v ValueObservation[string]) { h.Record(v.Target, v.Change) })
	defer stop()
	p.Request("a1", WithSource(SourceAgent, "edit"))
	q.Request("b1", WithSource(SourceKeyboard, "edit"))
	read := func(key string) (string, bool) {
		if key == "p" {
			return p.Value(), true
		}
		if key == "q" {
			return q.Value(), true
		}
		return "", false
	}
	write := func(key, v string) bool {
		if key == "p" {
			p.Sync(v, WithSource(SourceCode, "undo"))
			return true
		}
		return false
	}
	// Suppress observing the undo operation itself; app-level observers can label
	// these history operations separately.
	stop()
	if _, ok := h.UndoSource(SourceAgent, read, write); !ok || p.Value() != "a" || q.Value() != "b1" {
		t.Fatal("wrong undo")
	}
	p.Sync("a2", WithSource(SourceCode, "change"))
	if len(h.Records) != 1 {
		t.Fatal("detached observer")
	}
}
