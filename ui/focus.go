package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
)

// FocusScope manages keyboard traversal and temporary overlay focus for a control tree.
type FocusScope struct {
	Root                    *Node
	Controls                []*Control
	modal                   *Node
	modalControls           []*Control
	Focused, hover, restore *Control
	focusVisible            bool
	onClose                 func()
	typeahead               *behavior.Typeahead
	searchGroup             any
	popover                 bool
	anchor                  *Node
	dragging                *Control
	scrollDrag              *scrollDrag
	revision                uint64
	clipboardID             uint64
	clipboardRequest        ClipboardRequest
	clipboardPending        pendingClipboard
	ime                     imeTarget
}

// NewFocusScope registers the supplied controls for input dispatch within root.
func NewFocusScope(root *Node, controls ...*Control) *FocusScope {
	return &FocusScope{Root: root, Controls: controls}
}
func contains(n, target *Node) bool {
	if n == nil {
		return false
	}
	if n == target {
		return true
	}
	for _, ch := range n.Children {
		if contains(ch, target) {
			return true
		}
	}
	return false
}
func (f *FocusScope) active() (*Node, []*Control) {
	if f.modal != nil {
		return f.modal, f.modalControls
	}
	return f.Root, f.Controls
}
func (f *FocusScope) visibleControls() []*Control {
	root, controls := f.active()
	by := map[*Node]*Control{}
	for _, c := range controls {
		if !c.state.Disabled {
			by[c.Root] = c
		}
	}
	var out []*Control
	var walk func(*Node)
	walk = func(n *Node) {
		if c := by[n]; c != nil {
			out = append(out, c)
		}
		for _, v := range n.Children {
			walk(v)
		}
	}
	walk(root)
	return out
}

// Focus sets the active control and whether to show its focus indicator.
func (f *FocusScope) Focus(c *Control, visible bool) {
	if f.Focused != c {
		f.cancelClipboard()
		f.clearIME()
	}
	if visible && c != nil {
		f.Reveal(c.Root)
	}
	if f.Focused == c && f.focusVisible == visible {
		return
	}
	if old := f.Focused; old != nil {
		old.state.FocusVisible = false
		old.semantics.Focused = false
		if old.focus != nil && old != c {
			old.focus(false)
		}
		old.refresh()
	}
	if c != nil {
		c.state.FocusVisible = visible
		c.semantics.Focused = true
		if c.focus != nil && f.Focused != c {
			c.focus(true)
		}
		c.refresh()
	}
	f.Focused = c
	f.focusVisible = visible
	f.SyncIME()
}
func (f *FocusScope) tabStops() []*Control {
	cs := f.visibleControls()
	chosen := map[any]*Control{}
	for _, c := range cs {
		if c.group == nil {
			continue
		}
		prior := chosen[c.group]
		if prior == nil || (c.state.Checked && !prior.state.Checked) || c == f.Focused {
			chosen[c.group] = c
		}
	}
	if f.Focused != nil && f.Focused.group != nil {
		for _, c := range cs {
			if c == f.Focused {
				chosen[c.group] = c
				break
			}
		}
	}
	var stops []*Control
	emitted := map[any]bool{}
	for _, c := range cs {
		if c.group == nil {
			stops = append(stops, c)
		} else if !emitted[c.group] {
			emitted[c.group] = true
			stops = append(stops, chosen[c.group])
		}
	}
	return stops
}

// Tab moves to the next eligible tab stop, or the previous one when reverse is set.
func (f *FocusScope) Tab(reverse bool) {
	cs := f.tabStops()
	if len(cs) == 0 {
		f.Focus(nil, false)
		return
	}
	items := make([]behavior.FocusItem, 0, len(cs))
	by := map[string]*Control{}
	current := ""
	for _, c := range cs {
		key := fmt.Sprintf("%p", c)
		items = append(items, behavior.FocusItem{Key: key, Label: c.semantics.Name})
		by[key] = c
		if c == f.Focused {
			current = key
		}
	}
	r := behavior.NewRovingFocus(items, current, true)
	if current == "" {
		if reverse {
			r.Last()
		} else {
			r.First()
		}
	} else if reverse {
		r.Move(-1)
	} else {
		r.Move(1)
	}
	f.Focus(by[r.Current()], true)
}
func (f *FocusScope) groupNavigate(e ControlInput) bool {
	c := f.Focused
	if c == nil || c.group == nil {
		return false
	}
	items := []behavior.FocusItem{}
	by := map[string]*Control{}
	for _, member := range f.visibleControls() {
		if member.group == c.group {
			k := fmt.Sprintf("%p", member)
			items = append(items, behavior.FocusItem{Key: k, Label: member.semantics.Name})
			by[k] = member
		}
	}
	current := fmt.Sprintf("%p", c)
	r := behavior.NewRovingFocus(items, current, true)
	var key string
	if e.Kind == 4 {
		if f.searchGroup != c.group || f.typeahead == nil {
			f.searchGroup = c.group
			f.typeahead = behavior.NewTypeahead(700 * time.Millisecond)
		}
		at := e.At
		if at.IsZero() {
			at = time.Now()
		}
		key = f.typeahead.Push(e.Text, at, items, current)
	} else {
		switch e.Key {
		case 1073741904, 1073741906:
			key = r.Move(-1)
		case 1073741903, 1073741905:
			key = r.Move(1)
		case 1073741898:
			key = r.First()
		case 1073741901:
			key = r.Last()
		default:
			return false
		}
	}
	if target := by[key]; target != nil {
		f.Focus(target, true)
		if target.groupSelect {
			target.activateFrom(behavior.WithSource(behavior.SourceKeyboard, "roving-selection"))
		}
	}
	return true
}

// ShowOverlay activates an overlay with its own set of focusable controls.
func (f *FocusScope) ShowOverlay(root *Node, controls ...*Control) {
	if f.modal != nil {
		return
	}
	f.cancelDrag()
	f.revision++
	f.restore = f.Focused
	if f.hover != nil {
		f.hover.state.Hover = false
		f.hover.refresh()
		f.hover = nil
	}
	f.Focus(nil, false)
	f.modal = root
	f.modalControls = controls
	f.Tab(false)
}

// CloseOverlay dismisses the active overlay and restores the prior focus.
func (f *FocusScope) CloseOverlay() {
	if f.modal == nil {
		return
	}
	if f.hover != nil {
		f.hover.state.Hover = false
		f.hover.refresh()
		f.hover = nil
	}
	f.Focus(nil, false)
	f.revision++
	f.modal.Absolute = nil
	f.modal = nil
	f.popover = false
	f.anchor = nil
	f.modalControls = nil
	restore := f.restore
	f.restore = nil
	if f.onClose != nil {
		cb := f.onClose
		f.onClose = nil
		cb()
	}
	if restore != nil && contains(f.Root, restore.Root) && !restore.state.Disabled {
		f.Focus(restore, true)
	}
}

// OverlayOpen reports whether an overlay currently owns input.
func (f *FocusScope) OverlayOpen() bool { return f.modal != nil }

// ShowAnchored positions a popup against a rendered trigger. The focus scope
// owns dismissal and restores the trigger; the placement engine owns geometry.
func (f *FocusScope) ShowAnchored(anchor *Node, root *Node, controls []*Control, onClose func()) {
	if f.OverlayOpen() || anchor == nil {
		return
	}
	f.onClose = onClose
	f.ShowOverlay(root, controls...)
	f.popover = true
	f.anchor = anchor
}

// LayerTree returns the composed view and its layer transforms for presentation.
func (f *FocusScope) LayerTree() (*Node, []LayerPose) {
	if f.modal == nil {
		return f.Root, nil
	}
	if f.popover && f.anchor != nil {
		b := f.anchor.Bounds
		_, h := f.modal.Preferred()
		v := f.Root.Bounds
		p := behavior.PositionPopup(behavior.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H}, behavior.Point{X: b.W, Y: h}, behavior.Rect{X: v.X, Y: v.Y, W: v.W, H: v.H}, behavior.PositionOptions{Side: behavior.SideBottom, Align: behavior.AlignStart, Gap: 4, Padding: 8})
		f.modal.Absolute = &Rect{X: p.Rect.X, Y: p.Rect.Y, W: p.Rect.W, H: p.Rect.H}
		root := Box("stack", f.Root, f.modal)
		return root, []LayerPose{{Node: f.modal, Scale: 1, Opacity: 1}}
	}
	scrim := Box("bg-zinc-950")
	root := Box("stack", f.Root, scrim, f.modal)
	return root, []LayerPose{{Node: scrim, Scale: 1, Opacity: .55}, {Node: f.modal, Scale: 1, Opacity: 1}}
}
func (f *FocusScope) hit(x, y float64) *Control {
	root, cs := f.active()
	for i := len(cs) - 1; i >= 0; i-- {
		c := cs[i]
		if clippedHit(root, c.Root, x, y) {
			return c
		}
	}
	return nil
}
func (f *FocusScope) cancelDrag() {
	if f.scrollDrag != nil {
		f.scrollDrag = nil
		f.revision++
	}
	if c := f.dragging; c != nil {
		c.drag.Cancel()
		if c.dragCancel != nil {
			c.dragCancel()
		}
		f.dragging = nil
	}
}

// Handle dispatches an input event and reports whether it was handled.
func (f *FocusScope) Handle(e ControlInput) bool {
	if e.Kind == scene.IMEUpdateKind {
		return f.applyIMEUpdate(e)
	}
	if e.Kind == scene.IMECommitKind {
		return f.commitIME(e)
	}
	defer f.SyncIME()
	if e.IMEGeneration != 0 {
		f.SyncIME()
		if f.ime.generation != e.IMEGeneration {
			return false
		}
	}
	// Existing controls own one primary interaction; secondary contacts stay
	// available to future gesture consumers without clicking these controls.
	if e.PointerType != 0 && !e.Primary {
		return false
	}
	root, _ := f.active()
	if c := f.dragging; c != nil && (!contains(root, c.Root) || c.state.Disabled) {
		f.cancelDrag()
	}
	if f.Focused != nil && (!contains(root, f.Focused.Root) || f.Focused.state.Disabled) {
		f.Focus(nil, false)
	}
	switch e.Kind {
	case scene.ClipboardResultKind:
		return f.clipboardResult(e)
	case 10: // native scroll delta in logical pixels
		if f.modal != nil || f.dragging != nil || f.scrollDrag != nil {
			return false
		}
		if wheelScroll(root, e.X, e.Y, e.ScrollY) {
			f.revision++
			if f.hover != nil {
				f.hover.state.Hover = false
				f.hover.refresh()
				f.hover = nil
			}
			return true
		}
		return false
	case 11:
		f.cancelDrag()
		return true
	case 8:
		f.cancelDrag()
		f.Focus(nil, false)
		return true
	case 7: // native primary button down; slider opts in to drag capture
		if f.modal == nil {
			if n := scrollTrack(root, e.X, e.Y); n != nil {
				f.cancelDrag()
				t := n.Children[1].Bounds
				grab := t.H / 2
				if e.Y >= t.Y && e.Y < t.Y+t.H {
					grab = e.Y - t.Y
				}
				f.scrollDrag = &scrollDrag{node: n, grab: grab}
				f.scrollDrag.move(e.Y)
				f.revision++
				return true
			}
		}
		c := f.hit(e.X, e.Y)
		if c == nil || c.state.Disabled || c.drag == nil {
			return false
		}
		f.cancelDrag()
		f.Focus(c, false)
		if c.dragStart != nil {
			c.dragStart()
		}
		if _, ok := c.drag.Press(1, behavior.Point{X: e.X, Y: e.Y}); ok {
			f.dragging = c
			return true
		}
		return false
	case 6:
		if d := f.scrollDrag; d != nil {
			if !contains(root, d.node) {
				f.cancelDrag()
				return true
			}
			if d.move(e.Y) {
				f.revision++
				return true
			}
			return false
		}
		if c := f.dragging; c != nil {
			if ev, ok := c.drag.Move(1, behavior.Point{X: e.X, Y: e.Y}); ok && ev.Moved {
				c.activateAt(e.X, e.Y, behavior.WithSource(behavior.SourcePointer, "pointer"))
				return true
			}
			return false
		}
		c := f.hit(e.X, e.Y)
		if c == f.hover {
			return false
		}
		if f.hover != nil {
			f.hover.state.Hover = false
			f.hover.refresh()
		}
		f.hover = c
		if c != nil {
			c.state.Hover = true
			c.refresh()
		}
		return true
	case 2:
		if d := f.scrollDrag; d != nil {
			if contains(root, d.node) {
				d.move(e.Y)
			}
			f.cancelDrag()
			return true
		}
		if c := f.dragging; c != nil {
			_, ok := c.drag.End(1, behavior.Point{X: e.X, Y: e.Y})
			f.dragging = nil
			if ok {
				c.activateAt(e.X, e.Y, behavior.WithSource(behavior.SourcePointer, "pointer"))
			}
			return true
		}
		c := f.hit(e.X, e.Y)
		if c == nil {
			if f.popover {
				f.CloseOverlay()
			} else if f.modal == nil {
				f.Focus(nil, false)
			}
			return true
		}
		if c.state.Disabled {
			return false
		}
		f.Focus(c, false)
		if c.activate != nil {
			c.activateAt(e.X, e.Y, behavior.WithSource(behavior.SourcePointer, "pointer"))
		}
		return true
	case 4:
		if c := f.Focused; c != nil && c.text != nil {
			return c.text(e.Text)
		}
		return f.groupNavigate(e)
	case 5:
		if f.clipboardShortcut(e) {
			return true
		}
		if e.Key == 27 && (f.dragging != nil || f.scrollDrag != nil) {
			f.cancelDrag()
			return true
		}
		if e.Key == 9 {
			f.Tab(e.Shift)
			return true
		}
		if e.Key == 27 && f.modal != nil {
			f.CloseOverlay()
			return true
		}
		if f.groupNavigate(e) {
			return true
		}
		if c := f.Focused; c != nil && c.key != nil {
			return c.key(e)
		}
	}
	return false
}

// Disclosure keeps content identity while removing it from focus traversal when closed.

// InputIdentity captures the active control instances and interaction state.
// It stays on the actor. Presentation receives no control pointers.
type InputIdentity struct {
	root              *Node
	focused, dragging *Control
	epoch             uint64
	controls          []inputTarget
}

type inputTarget struct {
	control  *Control
	node     *Node
	revision uint64
}

// InputIdentity records the current focus, gesture, overlay and target order.
func (f *FocusScope) InputIdentity() InputIdentity {
	root, controls := f.active()
	id := InputIdentity{root: root, focused: f.Focused, dragging: f.dragging, epoch: f.revision}
	for _, c := range controls {
		id.controls = append(id.controls, inputTarget{c, c.Root, c.revision})
	}
	return id
}

// Matches checks identity, including replacement by visually identical controls.
func (id InputIdentity) Matches(f *FocusScope) bool {
	root, controls := f.active()
	if root != id.root || f.Focused != id.focused || f.dragging != id.dragging || f.revision != id.epoch || len(controls) != len(id.controls) {
		return false
	}
	for i, c := range controls {
		if id.controls[i] != (inputTarget{c, c.Root, c.revision}) {
			return false
		}
	}
	return true
}

// DropEligible checks that a retained target is inside the active interactive
// subtree and is not a disabled control. Modal overlays exclude background zones.
func (f *FocusScope) DropEligible(node *Node) bool {
	root, controls := f.active()
	if !contains(root, node) {
		return false
	}
	for _, c := range controls {
		if c.state.Disabled && contains(c.Root, node) {
			return false
		}
	}
	return true
}

// AccessibilitySwitches returns active, mounted switch controls, including
// disabled switches for semantics. It omits background modal controls and
// all editors. The renderer additionally intersects presented clip bounds.
func (f *FocusScope) AccessibilitySwitches() []*Control {
	root, controls := f.active()
	var out []*Control
	for _, c := range controls {
		if c != nil && c.semantics.Role == "switch" && c.semantics.Name != "" && contains(root, c.Root) {
			out = append(out, c)
		}
	}
	return out
}

// ActivateAccessibilitySwitch invokes the same validated behavior as pointer
// and keyboard activation without moving keyboard focus or writing signals.
func (f *FocusScope) ActivateAccessibilitySwitch(c *Control) bool {
	for _, active := range f.AccessibilitySwitches() {
		if active == c {
			return c.activateFrom(behavior.WithSource(behavior.SourceAccessibility, "click"))
		}
	}
	return false
}

// AccessibilityControls returns supported mounted semantic controls, never editors.
func (f *FocusScope) AccessibilityControls() []*Control {
	root, controls := f.active()
	var out []*Control
	for _, c := range controls {
		if c == nil || c.semantics.Name == "" || !contains(root, c.Root) {
			continue
		}
		if _, ok := c.AccessibilityProjection(); ok {
			out = append(out, c)
		}
	}
	return out
}

// AccessibilityProjection returns detached semantic metadata for supported controls.
func (c *Control) AccessibilityProjection() (scene.AccessibleControl, bool) {
	s := c.Semantics()
	result := scene.AccessibleControl{Name: s.Name, Disabled: s.Disabled}
	switch s.Role {
	case "switch":
		result.Role = scene.AccessibleSwitchRole
		result.Checked = s.Checked
	case "checkbox":
		result.Role = scene.AccessibleCheckboxRole
		result.Mixed = s.Indeterminate
		result.Checked = s.Checked && !s.Indeterminate
	case "radio":
		result.Role = scene.AccessibleRadioRole
		result.Checked = s.Checked
	case "select":
		if s.Expanded {
			return result, false
		}
		result.Role = scene.AccessibleSelectRole
		result.Value = s.Value
	case "option":
		result.Role = scene.AccessibleOptionRole
		result.Checked = s.Checked
	case "button":
		result.Role = scene.AccessibleButtonRole
	case "slider":
		if c.rangeSet == nil || c.rangeValue == nil {
			return result, false
		}
		result.Role = scene.AccessibleSliderRole
		result.Progress = c.rangeValue()
	default:
		return result, false
	}
	return result, result.Valid()
}

// ActivateAccessibility routes a compatible semantic action through the control's
// validated transition without moving keyboard focus or simulating a pointer.
func (f *FocusScope) ActivateAccessibility(c *Control, action scene.AccessibleAction, progress float64) bool {
	for _, active := range f.AccessibilityControls() {
		if active != c {
			continue
		}
		m, ok := c.AccessibilityProjection()
		if !ok || !m.Accepts(action, progress) {
			return false
		}
		d := behavior.WithSource(behavior.SourceAccessibility, "click")
		if action == scene.AccessibleClick {
			return c.activateFrom(d)
		}
		d = behavior.WithSource(behavior.SourceAccessibility, "range")
		v := m.Progress
		switch action {
		case scene.AccessibleSetProgress:
			v = int(math.Round(progress))
		case scene.AccessibleIncrement:
			v = min(100, v+sliderKeyboardStep)
		case scene.AccessibleDecrement:
			v = max(0, v-sliderKeyboardStep)
		}
		return behavior.Dispatch(d, c.beforeAction, func() { c.rangeSet(v) })
	}
	return false
}
