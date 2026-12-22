package behavior

import (
	"testing"
	"time"
)

func TestMoveResizePreview(t *testing.T) {
	b := Rect{0, 0, 100, 100}
	m := NewMove(Rect{20, 20, 40, 40}, MoveOptions{Bounds: &b, Step: Point{5, 5}})
	m.Begin()
	m.MoveBy(Point{29, 999})
	if got := m.Preview.Value(); got != (Rect{50, 60, 40, 40}) {
		t.Fatal(got)
	}
	m.Preview.Cancel()
	if got := m.Preview.Value(); got != (Rect{20, 20, 40, 40}) {
		t.Fatal("cancel")
	}
	m.Begin()
	m.Nudge(Point{-999, 2})
	m.Nudge(Point{5, 5})
	if got := m.Preview.Value(); got != (Rect{5, 25, 40, 40}) {
		t.Fatal(got)
	}
	_, changed := m.Preview.Commit()
	if !changed {
		t.Fatal("commit")
	}
	r := NewResize(Rect{30, 25, 40, 40}, ResizeOptions{Bounds: &b, Min: Point{20, 15}, Max: Point{50, 55}, Step: Point{5, 5}})
	if r.Begin(ResizeLeft | ResizeRight) {
		t.Fatal("invalid edges")
	}
	if !r.Begin(ResizeLeft | ResizeBottom) {
		t.Fatal("failed begin")
	}
	r.By(Point{-100, 100})
	if got := r.Preview.Value(); got != (Rect{20, 25, 50, 55}) {
		t.Fatal(got)
	}
	r.By(Point{100, -100})
	if got := r.Preview.Value(); got != (Rect{50, 25, 20, 15}) {
		t.Fatal(got)
	}
	r.Preview.Cancel()
	if r.Preview.Value() != (Rect{30, 25, 40, 40}) {
		t.Fatal("resize cancel")
	}
	if MoveMessage("Box", Point{}) == "" || ResizeMessage("Box", Rect{}) == "" {
		t.Fatal("messages")
	}
}
func TestSwipeActions(t *testing.T) {
	sw := NewSwipeActions(SwipeOptions{Leading: 60, Trailing: 80, AllowFull: true, FullSwipe: 120})
	sw.Begin()
	sw.By(-30)
	if sw.Release().Open {
		t.Fatal("below half")
	}
	sw.Begin()
	sw.By(45)
	got := sw.Release()
	if !got.Open || got.Offset != 60 {
		t.Fatal(got)
	}
	sw.Begin()
	sw.By(-50)
	if sw.Cancel() != 60 {
		t.Fatal("cancel")
	}
	sw.Close()
	sw.Begin()
	sw.By(-150)
	got = sw.Release()
	if !got.Activate || got.Direction != -1 || got.Open {
		t.Fatal(got)
	}
}
func TestHoldRepeatTiming(t *testing.T) {
	now := time.Unix(0, 0)
	h := NewHold(300*time.Millisecond, 100*time.Millisecond)
	h.Press(now)
	if h.Tick(now.Add(299*time.Millisecond)) != 0 || h.Tick(now.Add(300*time.Millisecond)) != 1 || h.Tick(now.Add(650*time.Millisecond)) != 3 || h.Tick(now.Add(650*time.Millisecond)) != 0 {
		t.Fatal("hold schedule")
	}
	h.Release()
	if h.Tick(now.Add(time.Hour)) != 0 {
		t.Fatal("held after release")
	}
	single := NewHold(time.Second, 0)
	single.Press(now)
	if single.Tick(now.Add(time.Second)) != 1 || single.Tick(now.Add(time.Hour)) != 0 {
		t.Fatal("one shot")
	}
	rep := NewRepeat(200*time.Millisecond, 50*time.Millisecond)
	if rep.Press(now) != 1 || rep.Press(now) != 0 || rep.Tick(now.Add(199*time.Millisecond)) != 0 || rep.Tick(now.Add(300*time.Millisecond)) != 3 {
		t.Fatal("repeat")
	}
	rep.Cancel()
	if rep.Tick(now.Add(time.Hour)) != 0 {
		t.Fatal("repeat canceled")
	}
}
func TestAreaAndSpans(t *testing.T) {
	a := Area{Bounds: Rect{10, 10, 100, 80}, Min: Point{0, -10}, Max: Point{100, 10}, Step: Point{10, 2}, FlipY: true}
	if got := a.At(Point{59, 30}); got != (Point{50, 6}) {
		t.Fatal(got)
	}
	if got := a.Position(Point{50, 0}); got != (Point{60, 50}) {
		t.Fatal(got)
	}
	s, e := NewSpans([]Span{{"a", "one", 10, 20}, {"b", "one", 30, 40}}, SpanOptions{Min: 0, Max: 100, Step: 5, MinLength: 5, MaxLength: 30, DisallowOverlap: true})
	if e != nil {
		t.Fatal(e)
	}
	s.Begin()
	if s.Draw("overlap", "one", 15, 25) || !s.Draw("new", "two", 5, 15) || !s.Move("new", "two", 98) || s.Move("a", "one", 35) {
		t.Fatal("draw/move constraints")
	}
	if s.Resize("a", 35, false) || !s.Resize("a", 28, false) || s.Rows()[0].End != 30 {
		t.Fatal("resize overlap/snap")
	}
	s.Cancel()
	if len(s.Rows()) != 2 || s.Rows()[0].End != 20 {
		t.Fatal("cancel")
	}
	s.Begin()
	s.Delete("b")
	out, changed := s.Drop()
	if !changed || len(out) != 1 {
		t.Fatal("delete")
	}
	if !IsSpanFree([]Span{{"a", "one", 0, 10}}, Span{"b", "one", 10, 20}) {
		t.Fatal("touching overlaps")
	}
	stacked := StackSpans([]Span{{"a", "one", 0, 10}, {"b", "one", 5, 20}, {"c", "one", 10, 15}, {"d", "two", 5, 20}})
	if len(stacked) != 4 || stacked[0].Lane != 0 || stacked[1].Lane != 1 || stacked[2].Lane != 0 || stacked[3].Lane != 0 {
		t.Fatal(stacked)
	}
	if SpansMessage("Moved", Span{"a", "one", 0, 10}) == "" {
		t.Fatal("message")
	}
}
