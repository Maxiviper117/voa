package behavior

import (
	"errors"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
)

// FocusItem uses a persistent application key rather than a transient layout index.
// The caller updates Bounds after layout and provides visible, enabled items.
type FocusItem struct {
	Key, Label       string
	Bounds           Rect
	Disabled, Hidden bool
}

// Eligible reports whether the item can receive focus.
func (i FocusItem) Eligible() bool { return i.Key != "" && !i.Disabled && !i.Hidden }

func focusIndex(items []FocusItem, key string) int {
	for i, item := range items {
		if item.Key == key {
			return i
		}
	}
	return -1
}

func cleanFocusItems(items []FocusItem) []FocusItem {
	seen := make(map[string]bool, len(items))
	result := make([]FocusItem, 0, len(items))
	for _, item := range items {
		if item.Key != "" && !seen[item.Key] {
			seen[item.Key] = true
			result = append(result, item)
		}
	}
	return result
}

// FocusRecovery retains the current key if possible, otherwise selects the
// next eligible item near its former index, then searches backwards.
func FocusRecovery(before, after []FocusItem, previous string) string {
	if i := focusIndex(after, previous); i >= 0 && after[i].Eligible() {
		return previous
	}
	if len(after) == 0 {
		return ""
	}
	i := max(0, min(focusIndex(before, previous), len(after)-1))
	for j := i; j < len(after); j++ {
		if after[j].Eligible() {
			return after[j].Key
		}
	}
	for j := i - 1; j >= 0; j-- {
		if after[j].Eligible() {
			return after[j].Key
		}
	}
	return ""
}

// KeepFocus recovers focus after a stable-key collection mutation. It never
// changes native focus directly; the returned key is the desired target.
func KeepFocus(before, after []FocusItem, previous string) string {
	return FocusRecovery(before, after, previous)
}

// RovingFocus maintains one tab stop among a group of items.
type RovingFocus struct {
	items   []FocusItem
	current string
	wrap    bool
}

// NewRovingFocus chooses an eligible starting item and configures wraparound.
func NewRovingFocus(items []FocusItem, initial string, wrap bool) *RovingFocus {
	f := &RovingFocus{wrap: wrap}
	f.items = cleanFocusItems(items)
	f.current = FocusRecovery(nil, f.items, initial)
	return f
}

// Current returns the key of the focused item.
func (f *RovingFocus) Current() string { return f.current }

// Items returns the items in navigation order.
func (f *RovingFocus) Items() []FocusItem { return slices.Clone(f.items) }

// TabStop reports whether key is the group's active tab stop.
func (f *RovingFocus) TabStop(key string) bool { return key != "" && key == f.current }

// SetItems replaces the group and reconciles the current focus.
func (f *RovingFocus) SetItems(items []FocusItem) string {
	prev := f.items
	f.items = cleanFocusItems(items)
	f.current = FocusRecovery(prev, f.items, f.current)
	return f.current
}

// Set moves focus to key if it is eligible.
func (f *RovingFocus) Set(key string) bool {
	if i := focusIndex(f.items, key); i < 0 || !f.items[i].Eligible() {
		return false
	}
	f.current = key
	return true
}

// First focuses the first eligible item.
func (f *RovingFocus) First() string {
	for _, item := range f.items {
		if item.Eligible() {
			f.current = item.Key
			break
		}
	}
	return f.current
}

// Last focuses the last eligible item.
func (f *RovingFocus) Last() string {
	for i := len(f.items) - 1; i >= 0; i-- {
		if f.items[i].Eligible() {
			f.current = f.items[i].Key
			break
		}
	}
	return f.current
}

// Move steps among eligible items, skipping disabled and hidden ones. At a
// boundary, focus remains on the last reachable item unless wrapping is enabled.
func (f *RovingFocus) Move(delta int) string {
	keys := make([]string, 0, len(f.items))
	index := -1
	for _, item := range f.items {
		if item.Eligible() {
			if item.Key == f.current {
				index = len(keys)
			}
			keys = append(keys, item.Key)
		}
	}
	if len(keys) == 0 {
		f.current = ""
		return ""
	}
	if index < 0 {
		if delta < 0 {
			f.current = keys[len(keys)-1]
		} else {
			f.current = keys[0]
		}
		return f.current
	}
	if f.wrap {
		index = (index + delta%len(keys) + len(keys)) % len(keys)
	} else if delta > len(keys)-1-index {
		index = len(keys) - 1
	} else if delta < -index {
		index = 0
	} else {
		index += delta
	}
	f.current = keys[index]
	return f.current
}

// FocusDirection specifies an axis and direction for keyboard navigation.
type FocusDirection uint8

// Focus directions describe movement in screen coordinates.
const (
	FocusLeft FocusDirection = iota + 1
	FocusRight
	FocusUp
	FocusDown
)

// NearestInDirection considers centers in the requested half plane, preferring
// overlapping cross-axis bounds, then short directional distance. Equal scores
// retain input order for deterministic navigation.
func NearestInDirection(origin Rect, items []FocusItem, direction FocusDirection, exclude string) string {
	c := origin.Center()
	bestKey := ""
	best := math.Inf(1)
	for _, item := range items {
		if !item.Eligible() || item.Key == exclude {
			continue
		}
		p := item.Bounds.Center()
		var along, cross, overlap float64
		switch direction {
		case FocusLeft, FocusRight:
			along = p.X - c.X
			if direction == FocusLeft {
				along = -along
			}
			cross = math.Abs(p.Y - c.Y)
			overlap = min(origin.Y+origin.H, item.Bounds.Y+item.Bounds.H) - max(origin.Y, item.Bounds.Y)
		case FocusUp, FocusDown:
			along = p.Y - c.Y
			if direction == FocusUp {
				along = -along
			}
			cross = math.Abs(p.X - c.X)
			overlap = min(origin.X+origin.W, item.Bounds.X+item.Bounds.W) - max(origin.X, item.Bounds.X)
		default:
			return ""
		}
		if along <= 0 {
			continue
		}
		score := math.Hypot(along, cross*2)
		if overlap <= 0 {
			score += cross + 2*along
		}
		if score < best {
			best, bestKey = score, item.Key
		}
	}
	return bestKey
}

// SpatialMove chooses a focus target by its position relative to the current item.
func SpatialMove(items []FocusItem, current string, direction FocusDirection) string {
	i := focusIndex(items, current)
	if i < 0 || !items[i].Eligible() {
		return FocusRecovery(nil, items, current)
	}
	if next := NearestInDirection(items[i].Bounds, items, direction, current); next != "" {
		return next
	}
	return current
}

// SpatialMove moves the tab stop to a spatial neighbor.
func (f *RovingFocus) SpatialMove(direction FocusDirection) string {
	f.current = SpatialMove(f.items, f.current, direction)
	return f.current
}

// Typeahead accumulates a timed prefix for keyboard navigation.
type Typeahead struct {
	timeout time.Duration
	query   string
	last    time.Time
}

// NewTypeahead configures the delay after which a new prefix begins.
func NewTypeahead(timeout time.Duration) *Typeahead {
	if timeout <= 0 {
		timeout = 700 * time.Millisecond
	}
	return &Typeahead{timeout: timeout}
}

// Reset clears the accumulated prefix.
func (t *Typeahead) Reset() { t.query = ""; t.last = time.Time{} }

// Query returns the current search prefix.
func (t *Typeahead) Query() string { return t.query }

// Push takes committed text, not keycodes or IME updates. The caller supplies
// event time. Repeated single-rune input cycles matching eligible items.
func (t *Typeahead) Push(text string, at time.Time, items []FocusItem, current string) string {
	if strings.TrimSpace(text) == "" && t.query == "" {
		return current
	}
	for _, r := range text {
		if unicode.IsControl(r) {
			return current
		}
	}
	if text == "" {
		return current
	}
	if t.query != "" && (at.Before(t.last) || at.Sub(t.last) > t.timeout) {
		t.Reset()
	}
	lower := strings.ToLower(text)
	cycle := t.query == "" || (len([]rune(lower)) == 1 && t.query == lower)
	if cycle {
		t.query = lower
	} else {
		t.query += lower
	}
	t.last = at
	if len(items) == 0 {
		return current
	}
	pos := focusIndex(items, current)
	start := max(0, pos+1)
	// When extending a prefix keep the focused match if it still qualifies.
	if !cycle && pos >= 0 {
		start = pos
	}
	for k := 0; k < len(items); k++ {
		item := items[(start+k)%len(items)]
		if item.Eligible() && strings.HasPrefix(strings.ToLower(strings.TrimSpace(item.Label)), t.query) {
			return item.Key
		}
	}
	return current
}

// Cell identifies a logical row and column.
type Cell struct{ Row, Col int }

// InvalidCell represents the absence of an eligible grid position.
var InvalidCell = Cell{-1, -1}

// GridFocus navigates logical cells, including cells outside the rendered window.
// The host maps logical cells to stable IDs and scrolls them into view.
type GridFocus struct {
	Rows, Cols int
	Current    Cell
	Wrap       bool
	blocked    map[Cell]bool
}

// NewGridFocus initializes grid dimensions, starting cell and wraparound policy.
func NewGridFocus(rows, cols int, initial Cell, wrap bool) *GridFocus {
	g := &GridFocus{Rows: max(0, rows), Cols: max(0, cols), Current: InvalidCell, Wrap: wrap, blocked: make(map[Cell]bool)}
	if !g.Set(initial) {
		g.First()
	}
	return g
}

// Eligible reports whether a cell is in bounds and unblocked.
func (g *GridFocus) Eligible(c Cell) bool {
	return c.Row >= 0 && c.Row < g.Rows && c.Col >= 0 && c.Col < g.Cols && !g.blocked[c]
}

// Set focuses a cell if it is eligible.
func (g *GridFocus) Set(c Cell) bool {
	if !g.Eligible(c) {
		return false
	}
	g.Current = c
	return true
}

// SetBlocked changes a cell's availability and reconciles focus.
func (g *GridFocus) SetBlocked(c Cell, blocked bool) {
	if blocked {
		g.blocked[c] = true
	} else {
		delete(g.blocked, c)
	}
	if !g.Eligible(g.Current) {
		g.First()
	}
}

// SetSize updates the grid bounds and reconciles the current cell.
func (g *GridFocus) SetSize(rows, cols int) {
	g.Rows, g.Cols = max(0, rows), max(0, cols)
	for c := range g.blocked {
		if c.Row >= g.Rows || c.Col >= g.Cols {
			delete(g.blocked, c)
		}
	}
	if !g.Eligible(g.Current) {
		g.First()
	}
}

// First focuses the first available cell in row order.
func (g *GridFocus) First() Cell {
	for r := 0; r < g.Rows; r++ {
		for c := 0; c < g.Cols; c++ {
			if g.Set(Cell{r, c}) {
				return g.Current
			}
		}
	}
	g.Current = InvalidCell
	return g.Current
}

// Last focuses the last available cell in row order.
func (g *GridFocus) Last() Cell {
	for r := g.Rows - 1; r >= 0; r-- {
		for c := g.Cols - 1; c >= 0; c-- {
			if g.Set(Cell{r, c}) {
				return g.Current
			}
		}
	}
	g.Current = InvalidCell
	return g.Current
}

// Move navigates in the requested direction while skipping blocked cells.
func (g *GridFocus) Move(dir FocusDirection) Cell {
	if !g.Eligible(g.Current) {
		return g.First()
	}
	dr, dc, bound := 0, 0, g.Cols
	switch dir {
	case FocusLeft:
		dc = -1
	case FocusRight:
		dc = 1
	case FocusUp:
		dr, bound = -1, g.Rows
	case FocusDown:
		dr, bound = 1, g.Rows
	default:
		return g.Current
	}
	c := g.Current
	for k := 0; k < bound; k++ {
		c.Row += dr
		c.Col += dc
		if g.Wrap {
			c.Row = (c.Row + g.Rows) % g.Rows
			c.Col = (c.Col + g.Cols) % g.Cols
		} else if c.Row < 0 || c.Row >= g.Rows || c.Col < 0 || c.Col >= g.Cols {
			break
		}
		if g.Set(c) {
			break
		}
	}
	return g.Current
}

// ByCell notifies only the old and new cell. Invalid locations are omitted.
func ByCell(old, next Cell, notify func(Cell, bool)) {
	if notify == nil || old == next {
		return
	}
	if old.Row >= 0 && old.Col >= 0 {
		notify(old, false)
	}
	if next.Row >= 0 && next.Col >= 0 {
		notify(next, true)
	}
}

// FieldHints describes the native input behavior requested by a field.
type FieldHints struct {
	InputMode, Autofill string
	Secret, Multiline   bool
}

// InputHints maps a field kind to platform-independent text input hints.
func InputHints(kind string) FieldHints {
	switch strings.ToLower(kind) {
	case "email":
		return FieldHints{InputMode: "email", Autofill: "email"}
	case "tel", "telephone", "phone":
		return FieldHints{InputMode: "tel", Autofill: "tel"}
	case "number", "integer", "pin":
		return FieldHints{InputMode: "numeric"}
	case "decimal":
		return FieldHints{InputMode: "decimal"}
	case "url":
		return FieldHints{InputMode: "url", Autofill: "url"}
	case "password":
		return FieldHints{InputMode: "text", Autofill: "current-password", Secret: true}
	case "new-password":
		return FieldHints{InputMode: "text", Autofill: "new-password", Secret: true}
	case "username":
		return FieldHints{InputMode: "text", Autofill: "username"}
	case "otp":
		return FieldHints{InputMode: "numeric", Autofill: "one-time-code"}
	case "search":
		return FieldHints{InputMode: "search"}
	case "textarea", "multiline":
		return FieldHints{InputMode: "text", Multiline: true}
	default:
		return FieldHints{InputMode: "text"}
	}
}

// ShortcutChord identifies a key and the modifiers required to invoke a shortcut.
type ShortcutChord struct {
	Key                    string
	Ctrl, Alt, Shift, Meta bool
}

func normalizeShortcutChord(chord ShortcutChord) ShortcutChord {
	chord.Key = strings.ToLower(strings.TrimSpace(chord.Key))
	return chord
}

// ShortcutEvent captures a chord and its repeat, text editing and composition context.
type ShortcutEvent struct {
	Chord                     ShortcutChord
	Repeat, InText, Composing bool
}

// ShortcutOptions controls when a binding can handle an event.
type ShortcutOptions struct {
	AllowRepeat, AllowInText bool
	Enabled                  func() bool
}
type shortcutBinding struct {
	chord   ShortcutChord
	action  func()
	options ShortcutOptions
}

// ShortcutRegistry tracks key bindings and the conditions under which they may fire.
type ShortcutRegistry struct {
	next     uint64
	bindings map[uint64]shortcutBinding
	order    []uint64
}

// NewShortcutRegistry creates an empty set of keyboard bindings.
func NewShortcutRegistry() *ShortcutRegistry {
	return &ShortcutRegistry{bindings: make(map[uint64]shortcutBinding)}
}

// Register binds an action to a chord and returns an unregister function.
func (r *ShortcutRegistry) Register(chord ShortcutChord, options ShortcutOptions, action func()) (func(), error) {
	chord = normalizeShortcutChord(chord)
	if chord.Key == "" || action == nil {
		return nil, errors.New("shortcut requires key and action")
	}
	if r.bindings == nil {
		r.bindings = make(map[uint64]shortcutBinding)
	}
	r.next++
	id := r.next
	r.bindings[id] = shortcutBinding{chord, action, options}
	r.order = append(r.order, id)
	return func() {
		delete(r.bindings, id)
		for i, k := range r.order {
			if k == id {
				r.order = slices.Delete(r.order, i, i+1)
				break
			}
		}
	}, nil
}

// Dispatch gives the newest enabled binding priority. It never fires while
// composing, and suppresses repeats and text editing unless explicitly enabled.
func (r *ShortcutRegistry) Dispatch(e ShortcutEvent) bool {
	if e.Composing {
		return false
	}
	chord := normalizeShortcutChord(e.Chord)
	for i := len(r.order) - 1; i >= 0; i-- {
		b, ok := r.bindings[r.order[i]]
		if !ok || b.chord != chord || e.Repeat && !b.options.AllowRepeat || e.InText && !b.options.AllowInText {
			continue
		}
		if b.options.Enabled != nil && !b.options.Enabled() {
			continue
		}
		b.action()
		return true
	}
	return false
}
