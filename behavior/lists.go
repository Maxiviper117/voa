package behavior

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ListOption is keyed independently from its label and current position.
type ListOption struct {
	ID, Label        string
	Disabled, Hidden bool
}

// Listbox tracks filtered options and a keyboard highlight independently of selection.
type Listbox struct {
	options     []ListOption
	query       string
	highlighted string
	visible     []ListOption
}

// NewListbox validates the initial options and establishes a highlight.
func NewListbox(options []ListOption) (*Listbox, error) {
	l := &Listbox{}
	if err := l.SetOptions(options); err != nil {
		return nil, err
	}
	return l, nil
}

// SetOptions replaces the options and reconciles the highlight with the filter.
func (l *Listbox) SetOptions(options []ListOption) error {
	seen := map[string]bool{}
	for _, o := range options {
		if o.ID == "" || seen[o.ID] {
			return fmt.Errorf("duplicate or empty option ID %q", o.ID)
		}
		seen[o.ID] = true
	}
	l.options = append([]ListOption(nil), options...)
	l.rebuild()
	return nil
}

// Query returns the current filter text.
func (l *Listbox) Query() string { return l.query }

// SetQuery updates the filter and reconciles the highlighted option.
func (l *Listbox) SetQuery(q string) { l.query = q; l.rebuild() }
func (l *Listbox) rebuild() {
	l.visible = l.visible[:0]
	type scored struct {
		option ListOption
		score  int
	}
	var scores []scored
	for _, o := range l.options {
		if o.Hidden {
			continue
		}
		score, ok := FuzzyScore(l.query, o.Label)
		if ok {
			scores = append(scores, scored{o, score})
		}
	}
	if strings.TrimSpace(l.query) != "" {
		sort.SliceStable(scores, func(i, j int) bool { return scores[i].score > scores[j].score })
	}
	for _, s := range scores {
		l.visible = append(l.visible, s.option)
	}
	for _, o := range l.visible {
		if o.ID == l.highlighted && !o.Disabled {
			return
		}
	}
	l.highlighted = ""
	for _, o := range l.visible {
		if !o.Disabled {
			l.highlighted = o.ID
			break
		}
	}
}

// Visible returns options matching the current query.
func (l *Listbox) Visible() []ListOption { return append([]ListOption(nil), l.visible...) }

// Highlighted returns the highlighted option ID or an empty string.
func (l *Listbox) Highlighted() string { return l.highlighted }

// Highlight targets an enabled visible option by ID.
func (l *Listbox) Highlight(id string) bool {
	for _, o := range l.visible {
		if o.ID == id && !o.Disabled {
			l.highlighted = id
			return true
		}
	}
	return false
}
func (l *Listbox) eligible() []string {
	out := make([]string, 0, len(l.visible))
	for _, o := range l.visible {
		if !o.Disabled {
			out = append(out, o.ID)
		}
	}
	return out
}

// Move advances through enabled results with optional wraparound.
func (l *Listbox) Move(delta int, wrap bool) string {
	ids := l.eligible()
	if len(ids) == 0 {
		l.highlighted = ""
		return ""
	}
	at := 0
	for i, id := range ids {
		if id == l.highlighted {
			at = i
			break
		}
	}
	if wrap {
		at = (at + delta%len(ids)) % len(ids)
		if at < 0 {
			at += len(ids)
		}
	} else if delta > len(ids)-1-at {
		at = len(ids) - 1
	} else if delta < -at {
		at = 0
	} else {
		at += delta
	}
	l.highlighted = ids[at]
	return l.highlighted
}

// Home highlights the first enabled result.
func (l *Listbox) Home() string {
	ids := l.eligible()
	if len(ids) == 0 {
		return ""
	}
	l.highlighted = ids[0]
	return l.highlighted
}

// End highlights the last enabled result.
func (l *Listbox) End() string {
	ids := l.eligible()
	if len(ids) == 0 {
		return ""
	}
	l.highlighted = ids[len(ids)-1]
	return l.highlighted
}

// Choose returns the highlighted option if it can be selected.
func (l *Listbox) Choose() (ListOption, bool) {
	for _, o := range l.visible {
		if o.ID == l.highlighted && !o.Disabled {
			return o, true
		}
	}
	return ListOption{}, false
}

// VirtualRow pairs a stable row key with its measured height.
type VirtualRow struct {
	Key  string
	Size float64
}

// VirtualItem locates a row by index and offset in the full list.
type VirtualItem struct {
	Key          string
	Index        int
	Offset, Size float64
}

// VirtualWindow describes the rows to render and the total scrollable extent.
type VirtualWindow struct {
	Start, End    int
	Offset, Total float64
	Items         []VirtualItem
}

// Virtualizer indexes row heights to find visible rows and their overscan neighbors.
// It uses prefix sums and binary search without creating native nodes.
type Virtualizer struct {
	rows     []VirtualRow
	offsets  []float64
	overscan int
}

// NewVirtualizer builds a height index with a margin measured in rows.
func NewVirtualizer(rows []VirtualRow, overscan int) (*Virtualizer, error) {
	v := &Virtualizer{overscan: max(0, overscan)}
	if err := v.SetRows(rows); err != nil {
		return nil, err
	}
	return v, nil
}

// SetRows validates replacement rows and rebuilds the height index.
func (v *Virtualizer) SetRows(rows []VirtualRow) error {
	seen := map[string]bool{}
	off := make([]float64, len(rows)+1)
	for i, r := range rows {
		if r.Key == "" || seen[r.Key] || r.Size <= 0 || math.IsInf(r.Size, 0) || math.IsNaN(r.Size) {
			return fmt.Errorf("invalid virtual row %q", r.Key)
		}
		seen[r.Key] = true
		off[i+1] = off[i] + r.Size
		if math.IsInf(off[i+1], 0) {
			return fmt.Errorf("virtual list size overflow")
		}
	}
	v.rows = append([]VirtualRow(nil), rows...)
	v.offsets = off
	return nil
}

// Total returns the combined height of all rows.
func (v *Virtualizer) Total() float64 {
	if len(v.offsets) == 0 {
		return 0
	}
	return v.offsets[len(v.offsets)-1]
}

// Window finds the rows needed for a scroll offset and viewport height.
func (v *Virtualizer) Window(scroll, viewport float64) VirtualWindow {
	n := len(v.rows)
	total := v.Total()
	if n == 0 || viewport <= 0 || math.IsNaN(scroll) || math.IsNaN(viewport) {
		return VirtualWindow{Total: total}
	}
	scroll = Clamp(scroll, 0, max(0, total-viewport))
	endPixel := min(total, scroll+viewport)
	first := sort.Search(n, func(i int) bool { return v.offsets[i+1] > scroll })
	end := sort.Search(n, func(i int) bool { return v.offsets[i] >= endPixel })
	start := max(0, first-min(v.overscan, n))
	end += min(n-end, v.overscan)
	w := VirtualWindow{Start: start, End: end, Offset: v.offsets[start], Total: total}
	for i := start; i < end; i++ {
		w.Items = append(w.Items, VirtualItem{v.rows[i].Key, i, v.offsets[i], v.rows[i].Size})
	}
	return w
}

// ScrollTo returns the offset that minimally exposes a row.
func (v *Virtualizer) ScrollTo(key string, scroll, viewport float64) (float64, bool) {
	if viewport <= 0 || math.IsNaN(viewport) || math.IsNaN(scroll) {
		return scroll, false
	}
	for i, r := range v.rows {
		if r.Key == key {
			start, end := v.offsets[i], v.offsets[i+1]
			if start < scroll || r.Size > viewport {
				scroll = start
			} else if end > scroll+viewport {
				scroll = end - viewport
			}
			return Clamp(scroll, 0, max(0, v.Total()-viewport)), true
		}
	}
	return scroll, false
}

// ScrollPicker selects the item whose center is nearest to the viewport center.
// Returns an explicit offset; native scroll/snap animations belong to adapters.
type ScrollPicker struct{ List *Virtualizer }

// Pick finds the item nearest the center of the viewport.
func (p ScrollPicker) Pick(scroll, viewport float64) (VirtualItem, bool) {
	if p.List == nil || len(p.List.rows) == 0 || viewport <= 0 || math.IsNaN(scroll) || math.IsNaN(viewport) {
		return VirtualItem{}, false
	}
	c := scroll + viewport/2
	v := p.List
	n := len(v.rows)
	i := sort.Search(n, func(i int) bool { return (v.offsets[i]+v.offsets[i+1])/2 >= c })
	if i == n {
		i = n - 1
	} else if i > 0 && math.Abs((v.offsets[i-1]+v.offsets[i])/2-c) <= math.Abs((v.offsets[i]+v.offsets[i+1])/2-c) {
		i--
	}
	r := v.rows[i]
	return VirtualItem{r.Key, i, v.offsets[i], r.Size}, true
}

// Snap computes the scroll offset for centering a keyed row.
func (p ScrollPicker) Snap(key string, viewport float64) (float64, bool) {
	if p.List == nil || viewport <= 0 || math.IsNaN(viewport) {
		return 0, false
	}
	for i, r := range p.List.rows {
		if r.Key == key {
			return Clamp(p.List.offsets[i]+r.Size/2-viewport/2, 0, max(0, p.List.Total()-viewport)), true
		}
	}
	return 0, false
}

// StickToBottom preserves the reader's explicit scroll position after content
// growth unless the viewer was within tolerance of the previous bottom.
type StickToBottom struct {
	Tolerance   float64
	Following   bool
	initialized bool
}

// NewStickToBottom sets how close to the bottom scrolling must be to follow updates.
func NewStickToBottom(tolerance float64) *StickToBottom {
	return &StickToBottom{Tolerance: max(0, tolerance), Following: true}
}

// OnScroll records whether the user is following the end of the content.
func (s *StickToBottom) OnScroll(offset, total, viewport float64) {
	if math.IsNaN(offset) || math.IsNaN(total) || math.IsNaN(viewport) {
		return
	}
	s.Following = max(0, total-viewport)-max(0, offset) <= s.Tolerance
	s.initialized = true
}

// ContentChanged computes the new scroll position while respecting the user's follow state.
func (s *StickToBottom) ContentChanged(offset, newTotal, viewport float64) float64 {
	if math.IsNaN(offset) || math.IsNaN(newTotal) || math.IsNaN(viewport) {
		return 0
	}
	bottom := max(0, newTotal-viewport)
	if s.Following || !s.initialized {
		s.Following = true
		s.initialized = true
		return bottom
	}
	return Clamp(offset, 0, bottom)
}

// Follow resumes following and returns the bottom scroll position.
func (s *StickToBottom) Follow(total, viewport float64) float64 {
	s.initialized = true
	s.Following = true
	return max(0, total-viewport)
}

// InlineEdit separates uncommitted draft from the controlled value. Commit
// detects external updates since editing began and accepts a validation gate.
type InlineEdit[T comparable] struct {
	value, original, draft T
	editing                bool
}

// NewInlineEdit starts an inline editor with the given committed value.
func NewInlineEdit[T comparable](value T) *InlineEdit[T] {
	return &InlineEdit[T]{value: value, draft: value, original: value}
}
func (e *InlineEdit[T]) Editing() bool { return e.editing }
func (e *InlineEdit[T]) Value() T      { return e.value }
func (e *InlineEdit[T]) Draft() T      { return e.draft }
func (e *InlineEdit[T]) Begin() bool {
	if e.editing {
		return false
	}
	e.original = e.value
	e.draft = e.value
	e.editing = true
	return true
}
func (e *InlineEdit[T]) SetDraft(v T) bool {
	if !e.editing {
		return false
	}
	e.draft = v
	return true
}
func (e *InlineEdit[T]) SetValue(v T) {
	e.value = v
	if !e.editing {
		e.draft = v
		e.original = v
	}
}
func (e *InlineEdit[T]) Cancel() bool {
	if !e.editing {
		return false
	}
	e.editing = false
	e.draft = e.value
	e.original = e.value
	return true
}
func (e *InlineEdit[T]) Commit(validate func(T) error) (T, error) {
	if !e.editing {
		return e.value, fmt.Errorf("not editing")
	}
	if e.value != e.original {
		return e.value, fmt.Errorf("value changed while editing")
	}
	if validate != nil {
		if err := validate(e.draft); err != nil {
			return e.value, err
		}
	}
	e.value = e.draft
	e.original = e.value
	e.editing = false
	return e.value, nil
}
