package behavior

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// SelectionModifiers specifies range extension and toggling for a selection gesture.
type SelectionModifiers struct{ Shift, Toggle bool }

// Selection owns selection membership keyed by application identity. Selecting
// a visible enabled item with Shift extends from the most recent anchor; Toggle
// changes membership, and Shift+Toggle unions the range. Hidden selected keys
// remain selected while still in the supplied collection.
type Selection struct {
	items    []FocusItem
	index    map[string]int
	selected map[string]bool
	anchor   string
	multiple bool
}

// NewSelection creates a single- or multiple-selection model for the items.
func NewSelection(items []FocusItem, multiple bool) *Selection {
	s := &Selection{multiple: multiple, selected: make(map[string]bool)}
	s.SetItems(items)
	return s
}

// Anchor returns the starting key for range selection.
func (s *Selection) Anchor() string { return s.anchor }

// Contains reports whether key is selected.
func (s *Selection) Contains(key string) bool { return s.selected[key] }

// Keys returns the selected keys in item order.
func (s *Selection) Keys() []string {
	out := make([]string, 0, len(s.selected))
	for _, item := range s.items {
		if s.selected[item.Key] {
			out = append(out, item.Key)
		}
	}
	return out
}

// SetItems reconciles the selection with a replacement item list.
func (s *Selection) SetItems(items []FocusItem) {
	s.items = cleanFocusItems(items)
	s.index = make(map[string]int, len(s.items))
	for i, item := range s.items {
		s.index[item.Key] = i
	}
	if s.selected == nil {
		s.selected = make(map[string]bool)
	}
	for key := range s.selected {
		if i := s.indexOf(key); i < 0 || s.items[i].Disabled {
			delete(s.selected, key)
		}
	}
	if i := s.indexOf(s.anchor); i < 0 || !s.items[i].Eligible() {
		s.anchor = ""
	}
}
func (s *Selection) indexOf(key string) int {
	if i, ok := s.index[key]; ok {
		return i
	}
	return -1
}

// Clear removes the current selection and range anchor.
func (s *Selection) Clear() { clear(s.selected); s.anchor = "" }

// Set replaces the selection with eligible keys.
func (s *Selection) Set(keys ...string) {
	s.Clear()
	for _, key := range keys {
		i := s.indexOf(key)
		if i < 0 || !s.items[i].Eligible() {
			continue
		}
		s.selected[key] = true
		s.anchor = key
		if !s.multiple {
			break
		}
	}
}

// SelectAll selects eligible items according to the selection mode.
func (s *Selection) SelectAll() {
	if !s.multiple {
		return
	}
	for _, i := range s.items {
		if i.Eligible() {
			s.selected[i.Key] = true
		}
	}
}

// Select applies a selection gesture to key using the supplied modifiers.
func (s *Selection) Select(key string, mods SelectionModifiers) bool {
	i := s.indexOf(key)
	if i < 0 || !s.items[i].Eligible() {
		return false
	}
	if !s.multiple {
		if mods.Toggle && s.selected[key] {
			s.Clear()
		} else {
			s.Set(key)
		}
		return true
	}
	if mods.Shift {
		j := s.indexOf(s.anchor)
		if j >= 0 && s.items[j].Eligible() {
			if !mods.Toggle {
				clear(s.selected)
			}
			for k := min(i, j); k <= max(i, j); k++ {
				if s.items[k].Eligible() {
					s.selected[s.items[k].Key] = true
				}
			}
			return true
		}
	}
	if mods.Toggle {
		if s.selected[key] {
			delete(s.selected, key)
		} else {
			s.selected[key] = true
		}
		s.anchor = key
	} else {
		s.Set(key)
	}
	return true
}

// Lasso tracks a rectangular selection and the keys selected before the drag.
type Lasso struct {
	start, current Point
	active         bool
	base           []string
}

// NewLasso creates an inactive rectangular selection gesture.
func NewLasso() *Lasso { return &Lasso{} }

// Begin records the drag origin and the selection to restore on cancellation.
func (l *Lasso) Begin(start Point, existing []string) {
	l.start, l.current, l.active = start, start, true
	l.base = slices.Clone(existing)
}

// Move updates the opposite corner and returns the selection rectangle.
func (l *Lasso) Move(p Point) Rect {
	if l.active {
		l.current = p
	}
	return l.Bounds()
}

// Bounds returns the normalized rectangle between the drag endpoints.
func (l *Lasso) Bounds() Rect { return NormalizeRect(l.start, l.current) }

// Active reports whether a selection drag is in progress.
func (l *Lasso) Active() bool { return l.active }

// Cancel ends the drag and returns the original selection.
func (l *Lasso) Cancel() []string { l.active = false; return slices.Clone(l.base) }

// End collects items within the gesture and optionally retains the original selection.
func (l *Lasso) End(items []FocusItem, additive bool) []string {
	x := l.Keys(items, additive)
	l.active = false
	l.base = slices.Clone(x)
	return x
}

// Keys returns an ordering-preserving union with the initial selection when
// additive. A nonempty drawn area selects items it intersects.
func (l *Lasso) Keys(items []FocusItem, additive bool) []string {
	if !l.active {
		return slices.Clone(l.base)
	}
	r := l.Bounds()
	seen := make(map[string]bool, len(items))
	base := make(map[string]bool, len(l.base))
	if additive {
		for _, key := range l.base {
			base[key] = true
		}
	}
	result := make([]string, 0)
	for _, item := range items {
		if item.Key == "" || seen[item.Key] {
			continue
		}
		seen[item.Key] = true
		if additive && base[item.Key] && !item.Disabled || item.Eligible() && r.W > 0 && r.H > 0 && r.Intersects(item.Bounds) {
			result = append(result, item.Key)
		}
	}
	return result
}

// CellRange describes a rectangular selection between two logical cells.
type CellRange struct {
	Anchor, Focus Cell
	Valid         bool
}

// NewCellRange creates an inclusive range from anchor to focus.
func NewCellRange(anchor, focus Cell) CellRange {
	return CellRange{Anchor: anchor, Focus: focus, Valid: anchor.Row >= 0 && anchor.Col >= 0 && focus.Row >= 0 && focus.Col >= 0}
}

// Extend returns a range with the original anchor and a new focus.
func (r CellRange) Extend(focus Cell) CellRange { return NewCellRange(r.Anchor, focus) }

// MinMax returns the upper-left and lower-right corners regardless of drag direction.
func (r CellRange) MinMax() (Cell, Cell) {
	return Cell{min(r.Anchor.Row, r.Focus.Row), min(r.Anchor.Col, r.Focus.Col)}, Cell{max(r.Anchor.Row, r.Focus.Row), max(r.Anchor.Col, r.Focus.Col)}
}

// Contains reports whether a cell lies in the inclusive range.
func (r CellRange) Contains(c Cell) bool {
	if !r.Valid {
		return false
	}
	lo, hi := r.MinMax()
	return lo.Row <= c.Row && c.Row <= hi.Row && lo.Col <= c.Col && c.Col <= hi.Col
}

// Count returns the number of cells covered by the range.
func (r CellRange) Count() uint64 {
	if !r.Valid {
		return 0
	}
	lo, hi := r.MinMax()
	a, b := uint64(hi.Row-lo.Row)+1, uint64(hi.Col-lo.Col)+1
	if a > math.MaxUint64/b {
		return math.MaxUint64
	}
	return a * b
}

// Each visits a rectangular range in row-major order. False stops visitation.
func (r CellRange) Each(fn func(Cell) bool) {
	if !r.Valid || fn == nil {
		return
	}
	lo, hi := r.MinMax()
	for row := lo.Row; ; row++ {
		for col := lo.Col; ; col++ {
			if !fn(Cell{row, col}) {
				return
			}
			if col == hi.Col {
				break
			}
		}
		if row == hi.Row {
			break
		}
	}
}

// ByCellRange visits only membership changes. It does not notify the overlap.
func ByCellRange(old, next CellRange, notify func(Cell, bool)) {
	if notify == nil {
		return
	}
	rangeDelta(old, next, func(c Cell) bool { notify(c, false); return true })
	rangeDelta(next, old, func(c Cell) bool { notify(c, true); return true })
}

// rangeDelta subtracts the overlapping rectangle as up to four nonoverlapping
// strips, avoiding O(area) work when a single row is added to a huge grid.
func rangeDelta(from, other CellRange, fn func(Cell) bool) {
	if !from.Valid {
		return
	}
	if !other.Valid {
		from.Each(fn)
		return
	}
	lo, hi := from.MinMax()
	olo, ohi := other.MinMax()
	r1, r2, c1, c2 := max(lo.Row, olo.Row), min(hi.Row, ohi.Row), max(lo.Col, olo.Col), min(hi.Col, ohi.Col)
	if r1 > r2 || c1 > c2 {
		from.Each(fn)
		return
	}
	if lo.Row < r1 {
		NewCellRange(lo, Cell{r1 - 1, hi.Col}).Each(fn)
	}
	if hi.Row > r2 {
		NewCellRange(Cell{r2 + 1, lo.Col}, hi).Each(fn)
	}
	// Emit the two side strips row by row for a stable ordering.
	if lo.Col < c1 || hi.Col > c2 {
		for row := r1; ; row++ {
			if lo.Col < c1 {
				NewCellRange(Cell{row, lo.Col}, Cell{row, c1 - 1}).Each(fn)
			}
			if hi.Col > c2 {
				NewCellRange(Cell{row, c2 + 1}, Cell{row, hi.Col}).Each(fn)
			}
			if row == r2 {
				break
			}
		}
	}
}

// CellRangeMessage formats the selected extent for an accessibility announcement.
func CellRangeMessage(r CellRange) string {
	if !r.Valid {
		return "No cells selected"
	}
	if r.Count() == 1 {
		return fmt.Sprintf("Cell %d, %d selected", r.Anchor.Row+1, r.Anchor.Col+1)
	}
	lo, hi := r.MinMax()
	return fmt.Sprintf("%d cells selected, rows %d to %d, columns %d to %d", r.Count(), lo.Row+1, hi.Row+1, lo.Col+1, hi.Col+1)
}

// CellsToText writes a tab-separated, CSV-style escaped table. Quotes,
// embedded newline and tab characters are preserved; an empty table produces
// empty text, and a one-cell empty row is encoded as "".
func CellsToText(rows [][]string) string {
	var result strings.Builder
	for i, row := range rows {
		if i > 0 {
			result.WriteByte('\n')
		}
		if len(row) == 0 {
			row = []string{""}
		}
		for j, cell := range row {
			if j > 0 {
				result.WriteByte('\t')
			}
			if cell == "" || strings.ContainsAny(cell, "\t\r\n\"") {
				result.WriteByte('"')
				result.WriteString(strings.ReplaceAll(cell, "\"", "\"\""))
				result.WriteByte('"')
			} else {
				result.WriteString(cell)
			}
		}
	}
	return result.String()
}

// TextToCells parses clipboard TSV (including quoted tabs/newlines and CRLF
// row delimiters) and rejects truncated quotes rather than silently losing data.
func TextToCells(text string) ([][]string, error) {
	if text == "" {
		return nil, nil
	}
	rows := [][]string{}
	row := []string{}
	var cell strings.Builder
	inQuote, closed := false, false
	flushCell := func() { row = append(row, cell.String()); cell.Reset(); closed = false }
	flushRow := func() { flushCell(); rows = append(rows, row); row = nil }
	for i := 0; i < len(text); i++ {
		b := text[i]
		if inQuote {
			if b == '"' {
				if i+1 < len(text) && text[i+1] == '"' {
					cell.WriteByte('"')
					i++
				} else {
					inQuote = false
					closed = true
				}
			} else {
				cell.WriteByte(b)
			}
			continue
		}
		switch b {
		case '\t':
			flushCell()
		case '\n':
			flushRow()
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			flushRow()
		case '"':
			if closed || cell.Len() != 0 {
				return nil, errors.New("unexpected quote in TSV cell")
			}
			inQuote = true
		default:
			if closed {
				return nil, errors.New("unexpected data after quoted TSV cell")
			}
			cell.WriteByte(b)
		}
	}
	if inQuote {
		return nil, errors.New("unterminated quoted TSV cell")
	}
	// A single terminating newline is conventional clipboard text.
	if len(row) > 0 || cell.Len() > 0 || closed || !(strings.HasSuffix(text, "\n") || strings.HasSuffix(text, "\r")) {
		flushRow()
	}
	return rows, nil
}
