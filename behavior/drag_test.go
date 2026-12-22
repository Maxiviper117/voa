package behavior

import (
	"slices"
	"testing"
	"time"
)

func TestDragCaptureThresholdAndCancel(t *testing.T) {
	d := NewDrag(DragThreshold)
	e, ok := d.Press(1, Point{10, 10})
	if !ok || !e.Capture || e.Started {
		t.Fatalf("bad press: %+v", e)
	}
	if _, ok := d.Press(2, Point{}); ok {
		t.Fatal("capture stolen")
	}
	if _, ok := d.Move(2, Point{100, 100}); ok {
		t.Fatal("wrong pointer")
	}
	if _, ok := d.Move(1, Point{11, 11}); ok {
		t.Fatal("below threshold reported")
	}
	e, ok = d.End(1, Point{11, 11})
	if !ok || !e.Release || e.ConsumeClick {
		t.Fatal("click swallowed")
	}
	d.Press(1, Point{10, 10})
	e, ok = d.Move(1, Point{13, 10})
	if !ok || !e.Started || e.Total.X != 3 || !e.ConsumeClick {
		t.Fatalf("bad activation: %+v", e)
	}
	e, ok = d.Move(1, Point{16, 10})
	if !ok || e.Started || e.Delta.X != 3 || e.Total.X != 6 {
		t.Fatalf("bad movement %+v", e)
	}
	e, ok = d.Cancel()
	if !ok || !e.Canceled || !e.Release || !e.ConsumeClick || d.Phase() != DragIdle {
		t.Fatal("cancel")
	}
	if _, ok := d.End(1, Point{}); ok {
		t.Fatal("late release")
	}
}
func TestReorderDraftCommit(t *testing.T) {
	r, e := NewReorder([]string{"a", "b", "c"})
	if e != nil {
		t.Fatal(e)
	}
	if !r.Grab("a") || !r.Place(2) || r.Place(3) || !slices.Equal(r.Rows(), []string{"b", "c", "a"}) {
		t.Fatal("reorder")
	}
	escaped := r.Rows()
	escaped[0] = "oops"
	if r.Rows()[0] != "b" {
		t.Fatal("mutable alias")
	}
	r.Cancel()
	if !slices.Equal(r.Rows(), []string{"a", "b", "c"}) {
		t.Fatal("cancel")
	}
	r.Grab("a")
	r.Step(1)
	res, changed := r.Drop()
	if !changed || !slices.Equal(res, []string{"b", "a", "c"}) {
		t.Fatal("drop")
	}
	r.Grab("a")
	_, changed = r.Drop()
	if changed {
		t.Fatal("noop committed")
	}
	if _, e := NewReorder([]string{"a", "a"}); e == nil {
		t.Fatal("duplicate accepted")
	}
	if ReorderMessage("Moved", "a", 1, 3) == "" {
		t.Fatal("announcement")
	}
}
func TestTreeReorderPreservesSubtree(t *testing.T) {
	initial := []TreeReorderRow{{"a", 0}, {"b", 1}, {"c", 2}, {"d", 0}, {"e", 1}, {"f", 0}}
	if SubtreeEnd(initial, 1) != 3 {
		t.Fatal("subtree")
	}
	r, e := NewTreeReorder(initial)
	if e != nil {
		t.Fatal(e)
	}
	r.Grab("a")
	if r.Place("c", 2) || !slices.Equal(r.Rows(), initial) {
		t.Fatal("cyclic move")
	}
	if !r.Place("f", 1) {
		t.Fatal("nest failed")
	}
	wanted := []TreeReorderRow{{"d", 0}, {"e", 1}, {"a", 1}, {"b", 2}, {"c", 3}, {"f", 0}}
	// With 'a' after e, depth 1 makes a another child of d, not a child of e.
	if !slices.Equal(r.Rows(), wanted) {
		t.Fatalf("got %+v", r.Rows())
	}
	r.Cancel()
	if !slices.Equal(r.Rows(), initial) {
		t.Fatal("cancel")
	}
	r.Grab("a")
	r.Place("f", 1)
	out, ok := r.Drop()
	if !ok || !slices.Equal(out, wanted) {
		t.Fatal("drop")
	}
	if _, e := NewTreeReorder([]TreeReorderRow{{"x", 2}}); e == nil {
		t.Fatal("invalid depth")
	}
	if TreeReorderMessage("Moved", "a", "d", 1, 1, 2) == "" {
		t.Fatal("message")
	}
	// Insert before an existing deep child, never adopt that child.
	base := []TreeReorderRow{{"x", 0}, {"y", 0}, {"z", 1}}
	out, ok = MoveTreeSubtree(base, "x", "z", 0)
	if !ok || out[1].Depth != 1 || treeParentMap(out)["z"] != "y" {
		t.Fatal("stole existing child")
	}
}
func TestTransferRulesAndCancel(t *testing.T) {
	tr, e := NewTransfer([]TransferList{{"one", []string{"a", "b"}}, {"two", []string{"c"}}, {"locked", nil}})
	if e != nil {
		t.Fatal(e)
	}
	tr.Allow = func(_, _, dest string) bool { return dest != "locked" }
	tr.Grab("a")
	if tr.MoveTo("locked", 0) || !tr.MoveTo("two", 1) {
		t.Fatal("transfer rules")
	}
	if got := tr.Lists(); !slices.Equal(got[0].Items, []string{"b"}) || !slices.Equal(got[1].Items, []string{"c", "a"}) {
		t.Fatal(got)
	}
	tr.Cancel()
	if len(tr.Lists()[0].Items) != 2 {
		t.Fatal("cancel")
	}
	tr.Grab("a")
	tr.Step(1, 0)
	out, changed := tr.Drop()
	if !changed || !slices.Equal(out[1].Items, []string{"a", "c"}) {
		t.Fatal("step")
	}
	if TransferMessage("Moved", "a", "two", 0, 2) == "" {
		t.Fatal("message")
	}
	if _, e := NewTransfer([]TransferList{{"x", []string{"a"}}, {"y", []string{"a"}}}); e == nil {
		t.Fatal("duplicate global item")
	}
}
func TestPreviewScrollAndSettle(t *testing.T) {
	p := NewDragPreview(Rect{10, 20, 30, 40}, Point{12, 24})
	if got := p.Update(Point{42, 64}); got != (Rect{40, 60, 30, 40}) {
		t.Fatal(got)
	}
	p.Close()
	if got := p.Update(Point{}); got.X != 40 {
		t.Fatal("closed preview changed")
	}
	scroll := NewAutoScroll(20, 100)
	view := Rect{0, 0, 100, 100}
	scroll.Update(Point{100, 100})
	if got := scroll.Step(view, Point{95, 50}, Point{200, 200}, time.Second); got != (Point{5, 50}) {
		t.Fatal(got)
	}
	scroll.Update(Point{50, 50})
	if got := scroll.Step(view, Point{50, 50}, Point{200, 200}, time.Second); got != (Point{}) {
		t.Fatal(got)
	}
	scroll.Stop()
	if got := scroll.Step(view, Point{}, Point{200, 200}, time.Second); got != (Point{}) {
		t.Fatal("stopped")
	}
	now := time.Unix(0, 0)
	d := SettleDraft("new", now, time.Second, func(a, b string) bool { return a == b })
	if v, active := d.Value("old", now); v != "new" || !active {
		t.Fatal(v)
	}
	if v, active := d.Value("new", now); v != "new" || active {
		t.Fatal("ack")
	}
	d = SettleDraft("new", now, time.Second, func(a, b string) bool { return a == b })
	if v, active := d.Value("old", now.Add(time.Second)); v != "old" || active {
		t.Fatal("timeout")
	}
}
