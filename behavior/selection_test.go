package behavior

import (
	"reflect"
	"slices"
	"testing"
)

func TestSelectionRangeAndReorder(t *testing.T) {
	items := focusFixture()
	s := NewSelection(items, true)
	s.Select("a", SelectionModifiers{})
	s.Select("e", SelectionModifiers{Shift: true})
	if !slices.Equal(s.Keys(), []string{"a", "c", "e"}) || s.Contains("b") || s.Contains("d") {
		t.Fatal(s.Keys())
	}
	s.Select("c", SelectionModifiers{Toggle: true})
	if !slices.Equal(s.Keys(), []string{"a", "e"}) {
		t.Fatal(s.Keys())
	}
	s.Select("c", SelectionModifiers{Shift: true, Toggle: true})
	if !slices.Equal(s.Keys(), []string{"a", "c", "e"}) {
		t.Fatal(s.Keys())
	}
	hidden := items[0]
	hidden.Hidden = true
	s.SetItems([]FocusItem{items[4], hidden, items[1]})
	if !slices.Equal(s.Keys(), []string{"e", "a"}) || s.Anchor() != "" {
		t.Fatal(s.Keys(), s.Anchor())
	}
	if s.Select("a", SelectionModifiers{}) || s.Select("b", SelectionModifiers{}) {
		t.Fatal("ineligible selection")
	}
	single := NewSelection(items, false)
	single.Set("a", "c")
	if !slices.Equal(single.Keys(), []string{"a"}) {
		t.Fatal(single.Keys())
	}
	single.Select("e", SelectionModifiers{Shift: true})
	if !slices.Equal(single.Keys(), []string{"e"}) {
		t.Fatal(single.Keys())
	}
}
func TestLassoCancelAndCommit(t *testing.T) {
	l := NewLasso()
	items := focusFixture()
	l.Begin(Point{40, 15}, []string{"e"})
	l.Move(Point{-1, -1})
	if got := l.Keys(items, true); !slices.Equal(got, []string{"a", "c", "e"}) {
		t.Fatal(got)
	}
	if got := l.Cancel(); !slices.Equal(got, []string{"e"}) || l.Active() {
		t.Fatal(got)
	}
	l.Begin(Point{0, 0}, nil)
	l.Move(Point{20, 20})
	if got := l.End(items, false); !slices.Equal(got, []string{"a"}) || l.Active() {
		t.Fatal(got)
	}
	if got := l.Keys(items, false); !slices.Equal(got, []string{"a"}) {
		t.Fatal(got)
	}
}
func TestCellRangeEfficientDelta(t *testing.T) {
	old := NewCellRange(Cell{100000, 0}, Cell{0, 0})
	next := old.Extend(Cell{100001, 0})
	// Extend retains the anchor, so test across reversed coordinates with explicit range.
	next = NewCellRange(Cell{100001, 0}, Cell{0, 0})
	var add, remove []Cell
	ByCellRange(old, next, func(c Cell, on bool) {
		if on {
			add = append(add, c)
		} else {
			remove = append(remove, c)
		}
	})
	if len(remove) != 0 || !slices.Equal(add, []Cell{{100001, 0}}) {
		t.Fatal(add, remove)
	}
	r := NewCellRange(Cell{1, 1}, Cell{3, 3})
	n := NewCellRange(Cell{2, 2}, Cell{4, 4})
	m := map[Cell]bool{}
	r.Each(func(c Cell) bool { m[c] = true; return true })
	ByCellRange(r, n, func(c Cell, on bool) {
		if on {
			m[c] = true
		} else {
			delete(m, c)
		}
	})
	if uint64(len(m)) != n.Count() {
		t.Fatal(m)
	}
	for c := range m {
		if !n.Contains(c) {
			t.Fatal(c)
		}
	}
	if msg := CellRangeMessage(NewCellRange(Cell{0, 0}, Cell{0, 0})); msg != "Cell 1, 1 selected" {
		t.Fatal(msg)
	}
}
func TestClipboardRoundTrip(t *testing.T) {
	input := [][]string{{"one", "two\tthree", "\nembedded", "\"quotes\""}, {"", ""}, {"single"}, {""}}
	got, err := TextToCells(CellsToText(input))
	if err != nil || !reflect.DeepEqual(got, input) {
		t.Fatalf("got %#v err %v", got, err)
	}
	got, err = TextToCells("a\tb\r\nc\t\r\n")
	if err != nil || !reflect.DeepEqual(got, [][]string{{"a", "b"}, {"c", ""}}) {
		t.Fatal(got, err)
	}
	if _, err = TextToCells("\"broken"); err == nil {
		t.Fatal("bad quote accepted")
	}
}
