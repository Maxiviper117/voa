package behavior

import (
	"slices"
	"testing"
	"time"
)

func focusFixture() []FocusItem {
	return []FocusItem{
		{Key: "a", Label: "Apple", Bounds: Rect{0, 0, 20, 20}},
		{Key: "b", Label: "Apricot", Bounds: Rect{30, 0, 20, 20}, Disabled: true},
		{Key: "c", Label: "Almond", Bounds: Rect{30, 0, 20, 20}},
		{Key: "d", Label: "Berry", Bounds: Rect{30, 30, 20, 20}, Hidden: true},
		{Key: "e", Label: "Banana", Bounds: Rect{0, 30, 20, 20}},
	}
}
func TestRovingFocusStableIdentityAndEligibility(t *testing.T) {
	items := focusFixture()
	f := NewRovingFocus(items, "b", true)
	if f.Current() != "a" {
		t.Fatalf("initial %s", f.Current())
	}
	if f.Move(1) != "c" || f.Move(1) != "e" || f.Move(1) != "a" || f.Move(-1) != "e" {
		t.Fatal("wrap or skipped eligibility")
	}
	if f.Set("d") || f.Set("b") || !f.Set("c") {
		t.Fatal("eligibility")
	}
	// Surviving keys are kept even when the visible order changes.
	f.SetItems([]FocusItem{items[4], items[2], items[0], items[1]})
	if !f.TabStop("c") || f.TabStop("a") {
		t.Fatal("identity lost on reorder")
	}
	f.SetItems([]FocusItem{items[4], items[0], items[1]})
	if f.Current() != "a" {
		t.Fatalf("recovery %s", f.Current())
	}
	f.SetItems([]FocusItem{items[1], items[3]})
	if f.Current() != "" || f.TabStop("") || f.Move(1) != "" {
		t.Fatal("unexpected focus on unavailable item")
	}
}
func TestSpatialFocus(t *testing.T) {
	items := focusFixture()
	f := NewRovingFocus(items, "a", false)
	if f.SpatialMove(FocusRight) != "c" || f.SpatialMove(FocusDown) != "e" || f.SpatialMove(FocusLeft) != "e" {
		t.Fatal("direction navigation")
	}
	if nearest := NearestInDirection(items[0].Bounds, items, FocusDown, "a"); nearest != "e" {
		t.Fatal(nearest)
	}
}
func TestTypeaheadTimeoutCycleAndMultiCharacter(t *testing.T) {
	x := NewTypeahead(time.Second)
	now := time.Unix(100, 0)
	items := focusFixture()
	if got := x.Push("a", now, items, "a"); got != "c" {
		t.Fatalf("cycle %q", got)
	}
	if got := x.Push("a", now.Add(100*time.Millisecond), items, "c"); got != "a" {
		t.Fatalf("cycle wrap %q", got)
	}
	if got := x.Push("l", now.Add(150*time.Millisecond), items, "a"); got != "c" {
		t.Fatalf("multi character %q", got)
	}
	if got := x.Push("b", now.Add(2*time.Second), items, "c"); got != "e" {
		t.Fatalf("timeout %q", got)
	}
	if got := x.Push("\n", now, items, "e"); got != "e" {
		t.Fatal("control key accepted")
	}
}
func TestGridFocusAndChangedCells(t *testing.T) {
	g := NewGridFocus(1000, 4, Cell{998, 1}, true)
	g.SetBlocked(Cell{999, 1}, true)
	if c := g.Move(FocusDown); c != (Cell{0, 1}) {
		t.Fatal(c)
	}
	var changed []Cell
	old := g.Current
	next := g.Move(FocusRight)
	ByCell(old, next, func(c Cell, _ bool) { changed = append(changed, c) })
	if !slices.Equal(changed, []Cell{{0, 1}, {0, 2}}) {
		t.Fatal(changed)
	}
	g.SetSize(0, 0)
	if g.Current != InvalidCell || g.Move(FocusDown) != InvalidCell {
		t.Fatal(g.Current)
	}
}
func TestShortcutRegistryScopedDispatch(t *testing.T) {
	r := NewShortcutRegistry()
	key := ShortcutChord{Key: "S", Ctrl: true}
	calls := []string{}
	_, err := r.Register(key, ShortcutOptions{}, func() { calls = append(calls, "base") })
	if err != nil {
		t.Fatal(err)
	}
	unregister, err := r.Register(key, ShortcutOptions{AllowInText: true}, func() { calls = append(calls, "upper") })
	if err != nil {
		t.Fatal(err)
	}
	if r.Dispatch(ShortcutEvent{Chord: key, Composing: true}) || r.Dispatch(ShortcutEvent{Chord: key, Repeat: true}) {
		t.Fatal("unsafe keyboard events accepted")
	}
	if !r.Dispatch(ShortcutEvent{Chord: key, InText: true}) {
		t.Fatal("text opted in")
	}
	unregister()
	unregister()
	if r.Dispatch(ShortcutEvent{Chord: key, InText: true}) || !r.Dispatch(ShortcutEvent{Chord: key}) || !slices.Equal(calls, []string{"upper", "base"}) {
		t.Fatal(calls)
	}
	if !InputHints("password").Secret || InputHints("email").InputMode != "email" {
		t.Fatal("bad hint mapping")
	}
}
