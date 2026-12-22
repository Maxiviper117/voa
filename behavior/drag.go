package behavior

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// DragThreshold is the default distance a press must travel to become a drag.
const DragThreshold = 3.0

// DragPhase distinguishes an idle pointer, a pending press and an active drag.
type DragPhase uint8

// Drag phases separate a press from movement beyond the threshold.
const (
	DragIdle DragPhase = iota
	DragPressed
	DragMoving
)

// DragEvent describes the pointer and movement at a drag transition.
type DragEvent struct {
	ID                                                              int64
	Start, Position, Delta, Total                                   Point
	Started, Moved, Ended, Canceled, ConsumeClick, Capture, Release bool
}

// Drag holds one pointer's capture lease. Feed pointer events and optionally
// coalesce moves yourself by calling Move once per frame with the latest event.
// Capture/Release request native capture; the caller must honor or Cancel.
type Drag struct {
	threshold   float64
	phase       DragPhase
	id          int64
	start, last Point
}

// NewDrag creates a pointer tracker with a movement threshold.
func NewDrag(threshold float64) *Drag {
	if math.IsNaN(threshold) || threshold < 0 || math.IsInf(threshold, 0) {
		threshold = DragThreshold
	}
	return &Drag{threshold: threshold}
}

// Phase returns the current stage of the gesture.
func (d *Drag) Phase() DragPhase { return d.phase }

// Press claims a pointer and records its starting position.
func (d *Drag) Press(id int64, p Point) (DragEvent, bool) {
	if d.phase != DragIdle || !dragPointFinite(p) {
		return DragEvent{}, false
	}
	d.id = id
	d.start = p
	d.last = p
	d.phase = DragPressed
	ev := DragEvent{ID: id, Start: p, Position: p, Capture: true}
	if d.threshold == 0 {
		d.phase = DragMoving
		ev.Started = true
	}
	return ev, true
}
func dragPointFinite(p Point) bool {
	return !math.IsNaN(p.X) && !math.IsNaN(p.Y) && !math.IsInf(p.X, 0) && !math.IsInf(p.Y, 0)
}

// Move updates the tracked pointer and checks for threshold crossing.
func (d *Drag) Move(id int64, p Point) (DragEvent, bool) {
	if d.phase == DragIdle || id != d.id || !dragPointFinite(p) {
		return DragEvent{}, false
	}
	total := Point{p.X - d.start.X, p.Y - d.start.Y}
	started := d.phase == DragPressed && math.Hypot(total.X, total.Y) >= d.threshold
	if started {
		d.phase = DragMoving
	}
	if d.phase != DragMoving {
		return DragEvent{}, false
	}
	result := DragEvent{ID: id, Start: d.start, Position: p, Total: total, Delta: Point{p.X - d.last.X, p.Y - d.last.Y}, Started: started, Moved: true, ConsumeClick: true}
	d.last = p
	return result, true
}

// End finishes the tracked gesture at the release position.
func (d *Drag) End(id int64, p Point) (DragEvent, bool) {
	if d.phase == DragIdle || id != d.id {
		return DragEvent{}, false
	}
	if !dragPointFinite(p) {
		return d.Cancel()
	}
	ev, ok := d.Move(id, p)
	if !ok {
		ev = DragEvent{ID: id, Start: d.start, Position: p, Total: Point{p.X - d.start.X, p.Y - d.start.Y}}
	}
	ev.Ended = true
	ev.Release = true
	ev.ConsumeClick = d.phase == DragMoving
	d.phase = DragIdle
	return ev, true
}

// Cancel abandons the current gesture and reports its final state.
func (d *Drag) Cancel() (DragEvent, bool) {
	if d.phase == DragIdle {
		return DragEvent{}, false
	}
	ev := DragEvent{ID: d.id, Start: d.start, Position: d.last, Total: Point{d.last.X - d.start.X, d.last.Y - d.start.Y}, Ended: true, Canceled: true, Release: true, ConsumeClick: d.phase == DragMoving}
	d.phase = DragIdle
	return ev, true
}

func dragUnique(keys []string) bool {
	seen := map[string]bool{}
	for _, k := range keys {
		if k == "" || seen[k] {
			return false
		}
		seen[k] = true
	}
	return true
}

// Reorder drafts a keyed list and commits only on Drop. Positions are final
// zero-based indexes, not pre-removal insertion indexes.
type Reorder struct {
	original, draft []string
	moving          string
}

// NewReorder validates the row keys and records their initial order.
func NewReorder(keys []string) (*Reorder, error) {
	if !dragUnique(keys) {
		return nil, fmt.Errorf("duplicate/empty reorder key")
	}
	return &Reorder{original: slices.Clone(keys)}, nil
}

// Rows returns a copy of the order including any pending move.
func (r *Reorder) Rows() []string {
	if r.moving != "" {
		return slices.Clone(r.draft)
	}
	return slices.Clone(r.original)
}

// Moving returns the grabbed key or an empty string when idle.
func (r *Reorder) Moving() string { return r.moving }

// Grab starts a draft move for the named row.
func (r *Reorder) Grab(key string) bool {
	if r.moving != "" || !slices.Contains(r.original, key) {
		return false
	}
	r.moving = key
	r.draft = slices.Clone(r.original)
	return true
}

// Place moves the grabbed row to an index in the draft.
func (r *Reorder) Place(index int) bool {
	if r.moving == "" || index < 0 || index >= len(r.draft) {
		return false
	}
	from := slices.Index(r.draft, r.moving)
	if from == index {
		return false
	}
	r.draft = slices.Delete(r.draft, from, from+1)
	r.draft = slices.Insert(r.draft, index, r.moving)
	return true
}

// Step shifts the grabbed row by a relative number of positions.
func (r *Reorder) Step(delta int) bool {
	if r.moving == "" {
		return false
	}
	return r.Place(slices.Index(r.draft, r.moving) + delta)
}

// Drop commits the draft and reports whether the order changed.
func (r *Reorder) Drop() ([]string, bool) {
	if r.moving == "" {
		return r.Rows(), false
	}
	changed := !slices.Equal(r.original, r.draft)
	r.original = slices.Clone(r.draft)
	r.Cancel()
	return r.Rows(), changed
}

// Cancel discards the draft and restores the committed order.
func (r *Reorder) Cancel() { r.moving = ""; r.draft = nil }

// ReorderMessage formats a row position announcement for a reorder action.
func ReorderMessage(action, key string, index, count int) string {
	return fmt.Sprintf("%s %s (%d of %d)", action, key, index+1, count)
}

// TreeReorderRow represents preorder reading order; descendants have greater depth.
type TreeReorderRow struct {
	Key   string
	Depth int
}

func validateReorderTree(rows []TreeReorderRow) bool {
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = r.Key
		if r.Depth < 0 || (i == 0 && r.Depth != 0) || (i > 0 && r.Depth > rows[i-1].Depth+1) {
			return false
		}
	}
	return dragUnique(keys)
}

// SubtreeEnd returns the exclusive end of a subtree or -1 for an invalid index.
func SubtreeEnd(rows []TreeReorderRow, index int) int {
	if index < 0 || index >= len(rows) {
		return -1
	}
	i := index + 1
	for i < len(rows) && rows[i].Depth > rows[index].Depth {
		i++
	}
	return i
}
func treeParentMap(rows []TreeReorderRow) map[string]string {
	result := map[string]string{}
	stack := []string{}
	for _, r := range rows {
		stack = stack[:r.Depth]
		if r.Depth > 0 {
			result[r.Key] = stack[r.Depth-1]
		} else {
			result[r.Key] = ""
		}
		stack = append(stack, r.Key)
	}
	return result
}
func treeIndex(rows []TreeReorderRow, key string) int {
	return slices.IndexFunc(rows, func(r TreeReorderRow) bool { return r.Key == key })
}

// MoveTreeSubtree keeps all descendants together, rejects cyclic moves, and
// clamps depth to avoid changing the parents of unrelated rows.
func MoveTreeSubtree(rows []TreeReorderRow, key, before string, depth int) ([]TreeReorderRow, bool) {
	if !validateReorderTree(rows) {
		return nil, false
	}
	start := treeIndex(rows, key)
	if start < 0 {
		return slices.Clone(rows), false
	}
	end := SubtreeEnd(rows, start)
	if before != "" {
		i := treeIndex(rows, before)
		if i < 0 || i >= start && i < end {
			return slices.Clone(rows), false
		}
	}
	block := slices.Clone(rows[start:end])
	remaining := append(slices.Clone(rows[:start]), rows[end:]...)
	at := len(remaining)
	if before != "" {
		at = treeIndex(remaining, before)
	}
	lo, hi := 0, 0
	if at > 0 {
		hi = remaining[at-1].Depth + 1
	}
	if at < len(remaining) {
		lo = remaining[at].Depth
	}
	if lo > hi {
		return slices.Clone(rows), false
	}
	depth = max(lo, min(hi, depth))
	diff := depth - block[0].Depth
	for i := range block {
		block[i].Depth += diff
	}
	next := slices.Insert(remaining, at, block...)
	if !validateReorderTree(next) {
		return slices.Clone(rows), false
	}
	oldParents, newParents := treeParentMap(rows), treeParentMap(next)
	for _, r := range next {
		if r.Key != key && oldParents[r.Key] != newParents[r.Key] {
			return slices.Clone(rows), false
		}
	}
	return next, !slices.Equal(rows, next)
}

// TreeReorder moves a row and its descendants together in a flattened tree.
type TreeReorder struct {
	original, draft []TreeReorderRow
	moving          string
}

// NewTreeReorder validates the initial tree order and row depths.
func NewTreeReorder(rows []TreeReorderRow) (*TreeReorder, error) {
	if !validateReorderTree(rows) {
		return nil, fmt.Errorf("invalid preorder tree")
	}
	return &TreeReorder{original: slices.Clone(rows)}, nil
}

// Rows returns the tree order including any pending subtree move.
func (t *TreeReorder) Rows() []TreeReorderRow {
	if t.moving != "" {
		return slices.Clone(t.draft)
	}
	return slices.Clone(t.original)
}

// Grab selects the root of the subtree to move.
func (t *TreeReorder) Grab(key string) bool {
	if t.moving != "" || treeIndex(t.original, key) < 0 {
		return false
	}
	t.moving = key
	t.draft = slices.Clone(t.original)
	return true
}

// Place previews insertion before a row at the requested nesting depth.
func (t *TreeReorder) Place(before string, depth int) bool {
	if t.moving == "" {
		return false
	}
	next, ok := MoveTreeSubtree(t.draft, t.moving, before, depth)
	if ok {
		t.draft = next
	}
	return ok
}

// Drop commits the subtree move and reports whether the tree changed.
func (t *TreeReorder) Drop() ([]TreeReorderRow, bool) {
	if t.moving == "" {
		return t.Rows(), false
	}
	changed := !slices.Equal(t.original, t.draft)
	t.original = slices.Clone(t.draft)
	t.Cancel()
	return t.Rows(), changed
}

// Cancel discards the pending subtree move.
func (t *TreeReorder) Cancel() { t.moving = ""; t.draft = nil }

// TreeReorderMessage describes a subtree's position and parent for an announcement.
func TreeReorderMessage(action, key, parent string, depth, index, count int) string {
	if parent == "" {
		parent = "root"
	}
	return fmt.Sprintf("%s %s, level %d under %s (%d of %d)", action, key, depth+1, parent, index+1, count)
}

// TransferList groups ordered item keys under a destination key.
type TransferList struct {
	Key   string
	Items []string
}

// Transfer tracks a draft move within or between ordered lists.
type Transfer struct {
	original, draft []TransferList
	moving          string
	Allow           func(item, from, to string) bool
}

func transferClone(lists []TransferList) []TransferList {
	out := slices.Clone(lists)
	for i := range out {
		out[i].Items = slices.Clone(out[i].Items)
	}
	return out
}

// NewTransfer validates the list and item keys before accepting transfers.
func NewTransfer(lists []TransferList) (*Transfer, error) {
	listKeys, items := []string{}, []string{}
	for _, l := range lists {
		listKeys = append(listKeys, l.Key)
		items = append(items, l.Items...)
	}
	if !dragUnique(listKeys) || !dragUnique(items) {
		return nil, fmt.Errorf("duplicate/empty list or item key")
	}
	return &Transfer{original: transferClone(lists)}, nil
}

// Lists returns the lists with the pending transfer applied.
func (t *Transfer) Lists() []TransferList {
	if t.moving != "" {
		return transferClone(t.draft)
	}
	return transferClone(t.original)
}
func transferFind(l []TransferList, item string) (int, int) {
	for i, ls := range l {
		if j := slices.Index(ls.Items, item); j >= 0 {
			return i, j
		}
	}
	return -1, -1
}

// Grab starts moving the item identified by key.
func (t *Transfer) Grab(key string) bool {
	from, _ := transferFind(t.original, key)
	if t.moving != "" || from < 0 {
		return false
	}
	t.moving = key
	t.draft = transferClone(t.original)
	return true
}

// MoveTo previews the grabbed item at a destination list and index.
func (t *Transfer) MoveTo(list string, index int) bool {
	if t.moving == "" {
		return false
	}
	from, i := transferFind(t.draft, t.moving)
	to := slices.IndexFunc(t.draft, func(l TransferList) bool { return l.Key == list })
	if to < 0 || from < 0 {
		return false
	}
	count := len(t.draft[to].Items)
	if to == from {
		count--
	}
	if index < 0 || index > count || to == from && index == i {
		return false
	}
	originalFrom, _ := transferFind(t.original, t.moving)
	if t.Allow != nil && !t.Allow(t.moving, t.original[originalFrom].Key, list) {
		return false
	}
	t.draft[from].Items = slices.Delete(t.draft[from].Items, i, i+1)
	t.draft[to].Items = slices.Insert(t.draft[to].Items, index, t.moving)
	return true
}

// Step moves the draft destination by relative list and item offsets.
func (t *Transfer) Step(listDelta, indexDelta int) bool {
	if t.moving == "" {
		return false
	}
	from, i := transferFind(t.draft, t.moving)
	to := from + listDelta
	if to < 0 || to >= len(t.draft) {
		return false
	}
	last := len(t.draft[to].Items)
	if to == from {
		last--
	}
	return t.MoveTo(t.draft[to].Key, max(0, min(last, i+indexDelta)))
}

// Drop commits the transfer and reports whether the lists changed.
func (t *Transfer) Drop() ([]TransferList, bool) {
	if t.moving == "" {
		return t.Lists(), false
	}
	changed := !slices.EqualFunc(t.original, t.draft, func(a, b TransferList) bool { return a.Key == b.Key && slices.Equal(a.Items, b.Items) })
	t.original = transferClone(t.draft)
	t.Cancel()
	return t.Lists(), changed
}

// Cancel discards the transfer and restores the committed lists.
func (t *Transfer) Cancel() { t.moving = ""; t.draft = nil }

// TransferMessage describes an item's destination and position for an announcement.
func TransferMessage(action, key, list string, index, count int) string {
	return fmt.Sprintf("%s %s in %s (%d of %d)", action, key, list, index+1, count)
}

// DragPreview describes an overlay copy; native renderer renders the copy.
type DragPreview struct {
	Bounds Rect
	Offset Point
	Active bool
}

// NewDragPreview records the pointer offset within the original bounds.
func NewDragPreview(bounds Rect, pointer Point) DragPreview {
	return DragPreview{bounds, Point{pointer.X - bounds.X, pointer.Y - bounds.Y}, true}
}

// Update positions the preview while preserving the grab offset.
func (p *DragPreview) Update(pointer Point) Rect {
	if p.Active {
		p.Bounds.X = pointer.X - p.Offset.X
		p.Bounds.Y = pointer.Y - p.Offset.Y
	}
	return p.Bounds
}

// Close deactivates the drag preview.
func (p *DragPreview) Close() { p.Active = false }

// AutoScroll returns a frame's actual scroll delta, clamped to remaining
// content. Caller passes the viewport, offset and content size each frame.
type AutoScroll struct {
	Edge, Speed float64
	Pointer     Point
	Active      bool
}

// NewAutoScroll configures the width and speed of edge-triggered scrolling.
func NewAutoScroll(edge, speed float64) *AutoScroll {
	if edge <= 0 {
		edge = 48
	}
	if speed <= 0 {
		speed = 720
	}
	return &AutoScroll{Edge: edge, Speed: speed}
}

// Update sets the pointer position used by the next scroll step.
func (a *AutoScroll) Update(p Point) { a.Pointer = p; a.Active = dragPointFinite(p) }

// Stop ends edge scrolling until the next pointer update.
func (a *AutoScroll) Stop() { a.Active = false }

// Step returns the scroll delta for the elapsed interval, clamped to the remaining content.
func (a *AutoScroll) Step(view Rect, offset, content Point, elapsed time.Duration) Point {
	if !a.Active || elapsed <= 0 || !view.Contains(a.Pointer) {
		return Point{}
	}
	axis := func(p, start, extent, off, size float64) float64 {
		edge := min(a.Edge, extent/2)
		if edge <= 0 {
			return 0
		}
		speed := 0.0
		if p < start+edge {
			speed = -(start + edge - p) / edge * a.Speed
		} else if p > start+extent-edge {
			speed = (p - start - extent + edge) / edge * a.Speed
		}
		return Clamp(off+speed*elapsed.Seconds(), 0, max(0, size-extent)) - off
	}
	return Point{axis(a.Pointer.X, view.X, view.W, offset.X, content.X), axis(a.Pointer.Y, view.Y, view.H, offset.Y, content.Y)}
}

// DraftSettlement tracks an optimistic draft until reconciliation or timeout.
type DraftSettlement[T any] struct {
	Draft   T
	Expires time.Time
	active  bool
	equal   func(T, T) bool
}

// SettleDraft starts a reconciliation window using the supplied equality test.
func SettleDraft[T any](draft T, now time.Time, timeout time.Duration, equal func(T, T) bool) *DraftSettlement[T] {
	if equal == nil {
		panic("draft equality required")
	}
	return &DraftSettlement[T]{draft, now.Add(max(0, timeout)), true, equal}
}
func (d *DraftSettlement[T]) Value(external T, now time.Time) (T, bool) {
	if !d.active || d.equal(external, d.Draft) || !now.Before(d.Expires) {
		d.active = false
		return external, false
	}
	return d.Draft, true
}
func (d *DraftSettlement[T]) Cancel() { d.active = false }

// Move performs one immediate reorder without exposing a draft.
func (r *Reorder) Move(key string, index int) ([]string, bool) {
	if !r.Grab(key) {
		return r.Rows(), false
	}
	r.Place(index)
	return r.Drop()
}

// Move performs a grab, placement and drop as one transfer.
func (t *Transfer) Move(key, list string, index int) ([]TransferList, bool) {
	if !t.Grab(key) {
		return t.Lists(), false
	}
	t.MoveTo(list, index)
	return t.Drop()
}

// Step moves the grabbed subtree among insertion slots.
// A horizontal step changes the depth by one level. A failed step preserves the draft.
func (t *TreeReorder) Step(vertical, horizontal int) bool {
	if t.moving == "" {
		return false
	}
	start := treeIndex(t.draft, t.moving)
	end := SubtreeEnd(t.draft, start)
	depth := t.draft[start].Depth + horizontal
	before := ""
	if vertical < 0 {
		if start == 0 {
			return false
		}
		before = t.draft[start-1].Key
	} else if vertical > 0 {
		if end >= len(t.draft) {
			return false
		}
		next := SubtreeEnd(t.draft, end)
		if next < len(t.draft) {
			before = t.draft[next].Key
		}
	} else if end < len(t.draft) {
		before = t.draft[end].Key
	}
	return t.Place(before, depth)
}

// ScrollTarget is a snapshot of one scrollable ancestor. Pass innermost first.
type ScrollTarget struct {
	View            Rect
	Offset, Content Point
}

// StepNested finds an eligible scroller independently for each axis. Outer
// scrollers only participate when inner content cannot scroll that axis.
func (a *AutoScroll) StepNested(targets []ScrollTarget, elapsed time.Duration) []Point {
	out := make([]Point, len(targets))
	xDone, yDone := false, false
	for i, target := range targets {
		delta := a.Step(target.View, target.Offset, target.Content, elapsed)
		if !xDone && delta.X != 0 {
			out[i].X = delta.X
			xDone = true
		}
		if !yDone && delta.Y != 0 {
			out[i].Y = delta.Y
			yDone = true
		}
		if xDone && yDone {
			break
		}
	}
	return out
}
