package ui

import (
	"fmt"
	"github.com/Maxiviper117/voa/behavior"
	"math"
	"time"
)

type ControlInput struct {
	Kind          int
	X, Y          float64
	Key           int
	Shift, Repeat bool
	Text          string
	At            time.Time
}
type Semantics struct {
	Role, Name, Value                                                string
	Checked, Indeterminate, Disabled, Focused, Expanded, Highlighted bool
}
type Control struct {
	Root         *Node
	state        ControlState
	semantics    Semantics
	update       func()
	activate     func(float64, float64)
	key          func(ControlInput) bool
	text         func(string) bool
	focus        func(bool)
	group        any
	groupKey     string
	groupSelect  bool
	drag         *behavior.Drag
	dragStart    func()
	dragCancel   func()
	beforeAction func(*behavior.ChangeDetails)
	revision     uint64
}

func (c *Control) Semantics() Semantics {
	v := c.semantics
	v.Checked = c.state.Checked
	v.Indeterminate = c.state.Indeterminate
	v.Disabled = c.state.Disabled
	v.Expanded = c.state.Open
	v.Highlighted = c.state.Highlighted
	return v
}
func (c *Control) refresh() {
	c.revision++
	if c.update != nil {
		c.update()
	}
}
func (c *Control) Activate() { c.activateFrom(behavior.WithSource(behavior.SourceCode, "activate")) }
func (c *Control) activateFrom(d behavior.ChangeDetails) bool {
	b := c.Root.Bounds
	return c.activateAt(b.X+b.W/2, b.Y+b.H/2, d)
}
func (c *Control) activateAt(x, y float64, d behavior.ChangeDetails) bool {
	if c.state.Disabled || c.activate == nil {
		return false
	}
	return behavior.Dispatch(d, c.beforeAction, func() { c.activate(x, y) })
}

type ControlOptions struct {
	Styles        Styles
	Disabled      *Signal[bool]
	Indeterminate *Signal[bool] // checkbox only
	BeforeAction  func(*behavior.ChangeDetails)
}

func attach(s *Scope, c *Control, opts ControlOptions, slots map[string]slot, read func(Read)) *Control {
	c.beforeAction = opts.BeforeAction
	c.update = func() { styleSlots(c.state, slots, opts.Styles) }
	s.Effect(func(r Read) {
		if opts.Disabled != nil {
			c.state.Disabled = opts.Disabled.Get(r)
		}
		if read != nil {
			read(r)
		}
		c.refresh()
	})
	return c
}
func checkKey(c *Control, e ControlInput) bool {
	if e.Key == 32 || e.Key == 13 {
		if !e.Repeat {
			c.activateFrom(behavior.WithSource(behavior.SourceKeyboard, "activate"))
		}
		return true
	}
	return false
}
func ActionButton(s *Scope, label string, onClick func(), opts ControlOptions) *Control {
	n := Button(label, "", nil)
	c := &Control{Root: n, semantics: Semantics{Role: "button", Name: label}}
	c.activate = func(float64, float64) {
		if onClick != nil {
			onClick()
		}
	}
	c.key = func(e ControlInput) bool { return checkKey(c, e) }
	return attach(s, c, opts, map[string]slot{"root": {n, "h-9 px-4 text-sm", "rounded-lg bg-zinc-950 text-white font-normal border border-zinc-950 hover:bg-zinc-700 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100 disabled:border-zinc-200 disabled:text-zinc-400"}}, nil)
}
func Checkbox(s *Scope, label string, value *Signal[bool], opts ControlOptions) *Control {
	mark := Icon("heroicons/check", "")
	dash := Box("")
	shell := Box("")
	lbl := Text(label, "")
	root := Box("", shell, lbl)
	c := &Control{Root: root, semantics: Semantics{Role: "checkbox", Name: label}}
	c.activate = func(float64, float64) {
		if opts.Indeterminate != nil && opts.Indeterminate.Peek() {
			s.rt.Batch(func() { opts.Indeterminate.Set(false); value.Set(true) })
			return
		}
		value.Update(func(v bool) bool { return !v })
	}
	c.key = func(e ControlInput) bool { return checkKey(c, e) }
	return attach(s, c, opts, map[string]slot{
		"root":      {root, "flex-row items-center gap-2.5 h-7", ""},
		"control":   {shell, "size-4.5 items-center justify-center", "rounded border border-zinc-500 bg-white checked:bg-zinc-950 checked:border-zinc-950 indeterminate:bg-zinc-950 indeterminate:border-zinc-950 hover:border-zinc-600 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100 disabled:border-zinc-200"},
		"indicator": {mark, "size-3.5", "text-white disabled:text-zinc-400"},
		"mixed":     {dash, "w-2.5 h-0.5", "bg-white rounded-full disabled:bg-zinc-400"},
		"label":     {lbl, "text-sm", "text-zinc-950 disabled:text-zinc-400"},
	}, func(r Read) {
		c.state.Checked = value.Get(r)
		if opts.Indeterminate != nil {
			c.state.Indeterminate = opts.Indeterminate.Get(r)
		}
		if c.state.Indeterminate {
			shell.Children = []*Node{dash}
		} else if c.state.Checked {
			shell.Children = []*Node{mark}
		} else {
			shell.Children = nil
		}
	})
}
func Switch(s *Scope, label string, value *Signal[bool], opts ControlOptions) *Control {
	knob := Box("")
	track := Box("", knob)
	lbl := Text(label, "")
	root := Box("", track, lbl)
	c := &Control{Root: root, semantics: Semantics{Role: "switch", Name: label}}
	c.activate = func(float64, float64) { value.Update(func(v bool) bool { return !v }) }
	c.key = func(e ControlInput) bool { return checkKey(c, e) }
	return attach(s, c, opts, map[string]slot{
		"root":      {root, "h-7 flex-row items-center gap-3", ""},
		"control":   {track, "flex-row w-9 h-5 p-0.5 items-center", "bg-zinc-300 rounded-full justify-start checked:bg-zinc-950 checked:justify-end focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100"},
		"indicator": {knob, "size-4", "bg-white rounded-full"},
		"label":     {lbl, "text-sm", "text-zinc-950 disabled:text-zinc-400"},
	}, func(r Read) { c.state.Checked = value.Get(r) })
}
func Radio(s *Scope, label string, value *Signal[string], choice string, opts ControlOptions) *Control {
	dot := Box("")
	shell := Box("")
	lbl := Text(label, "")
	root := Box("", shell, lbl)
	c := &Control{Root: root, semantics: Semantics{Role: "radio", Name: label}, group: value, groupKey: choice, groupSelect: true}
	c.activate = func(float64, float64) { value.Set(choice) }
	c.key = func(e ControlInput) bool { return checkKey(c, e) }
	return attach(s, c, opts, map[string]slot{
		"root":      {root, "flex-row items-center gap-2.5 h-7", ""},
		"control":   {shell, "size-4.5 items-center justify-center", "rounded-full border border-zinc-500 bg-white checked:border-zinc-950 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100"},
		"indicator": {dot, "size-2.5", "rounded-full bg-zinc-950"},
		"label":     {lbl, "text-sm", "text-zinc-950 disabled:text-zinc-400"},
	}, func(r Read) {
		c.state.Checked = value.Get(r) == choice
		if c.state.Checked {
			shell.Children = []*Node{dot}
		} else {
			shell.Children = nil
		}
	})
}
func TextInput(s *Scope, label string, value *Signal[string], opts ControlOptions) *Control {
	n := makeNode("input", "", "")
	c := &Control{Root: n, semantics: Semantics{Role: "textbox", Name: label}}
	caret := 0
	focused := false
	c.focus = func(v bool) {
		focused = v
		if focused {
			caret = len([]rune(value.Peek()))
			n.Caret = caret
		} else {
			n.Caret = -1
		}
	}
	c.activate = func(float64, float64) {}
	write := func(v string) {
		caret = min(caret, len([]rune(v)))
		value.Set(v)
		if focused {
			n.Caret = caret
		}
	}
	c.text = func(v string) bool {
		old := []rune(value.Peek())
		i := min(caret, len(old))
		add := []rune(v)
		if len(old)+len(add) > 256 {
			return false
		}
		a := append([]rune{}, old[:i]...)
		a = append(a, add...)
		a = append(a, old[i:]...)
		caret = i + len(add)
		write(string(a))
		return true
	}
	c.key = func(e ControlInput) bool {
		old := []rune(value.Peek())
		i := min(caret, len(old))
		switch e.Key {
		case 8:
			if i > 0 {
				caret = i - 1
				write(string(append(append([]rune{}, old[:i-1]...), old[i:]...)))
			}
		case 127:
			if i < len(old) {
				write(string(append(append([]rune{}, old[:i]...), old[i+1:]...)))
			}
		case 1073741904:
			caret = max(0, i-1)
			n.Caret = caret
		case 1073741903:
			caret = min(len(old), i+1)
			n.Caret = caret
		case 1073741898:
			caret = 0
			n.Caret = caret
		case 1073741901:
			caret = len(old)
			n.Caret = caret
		default:
			return false
		}
		return true
	}
	return attach(s, c, opts, map[string]slot{"root": {n, "h-9 px-3 text-sm", "bg-white border border-zinc-300 rounded-lg text-zinc-950 hover:border-zinc-400 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100 disabled:text-zinc-400"}}, func(r Read) {
		v := value.Get(r)
		n.Label = v
		c.semantics.Value = v
		caret = min(caret, len([]rune(v)))
		if focused {
			n.Caret = caret
		}
	})
}
func Slider(s *Scope, label string, value *Signal[int], opts ControlOptions) *Control {
	fill, empty := Box(""), Box("")
	rail := Box("", fill, empty)
	bar := Box("justify-center", rail)
	thumb := Box("")
	before, after := Box(""), Box("flex-1")
	overlay := Box("flex-row items-center", before, thumb, after)
	track := Box("", bar, overlay)
	desc := Text("", "")
	root := Box("", track, desc)
	c := &Control{Root: root, semantics: Semantics{Role: "slider", Name: label}, drag: behavior.NewDrag(behavior.DragThreshold)}
	original := value.Peek()
	c.dragStart = func() { original = value.Peek() }
	c.dragCancel = func() { value.Set(original) }
	set := func(v int) { value.Set(max(0, min(100, v))) }
	c.activate = func(x, y float64) {
		b := track.Bounds
		tw := thumb.Bounds.W
		span := max(1, b.W-tw)
		set(int(math.Round(100 * (x - b.X - tw/2) / span)))
	}
	c.key = func(e ControlInput) bool {
		switch e.Key {
		case 1073741904, 1073741905:
			set(value.Peek() - 5)
		case 1073741903, 1073741906:
			set(value.Peek() + 5)
		case 1073741898:
			set(0)
		case 1073741901:
			set(100)
		default:
			return false
		}
		return true
	}
	c = attach(s, c, opts, map[string]slot{
		"root":      {root, "flex-row items-center h-8 gap-3", ""},
		"control":   {track, "stack w-52 h-6", ""},
		"track":     {rail, "h-1.5 flex-row items-center", "rounded-full bg-zinc-200"},
		"indicator": {fill, "h-1.5", "rounded-full bg-zinc-950 disabled:bg-zinc-400"},
		"remainder": {empty, "flex-1 h-1.5", ""},
		"thumb":     {thumb, "size-4", "bg-white rounded-full border-2 border-zinc-950 hover:border-zinc-600 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:border-zinc-400"},
		"label":     {desc, "w-12 text-sm", "text-zinc-600"},
	}, func(r Read) {
		v := max(0, min(100, value.Get(r)))
		desc.Label = fmt.Sprintf("%d%%", v)
		c.semantics.Value = desc.Label
	})
	base := c.update
	c.update = func() {
		base()
		v := float64(max(0, min(100, value.Peek()))) / 100
		span := max(0, track.Style.W-thumb.Style.W)
		pos := span * v
		before.Style.W = pos
		if pos <= 0 {
			overlay.Children = []*Node{thumb, after}
		} else {
			overlay.Children = []*Node{before, thumb, after}
		}
		fill.Style.W = pos + thumb.Style.W/2
		rail.Children = []*Node{fill, empty}
	}
	c.refresh()
	return c
}

// FocusScope retains control identity by pointer even when layout or order changes.
// Modal layers restrict pointer and keyboard routing to the active layer.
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
	revision                uint64
}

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
func (f *FocusScope) Focus(c *Control, visible bool) {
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
	f.modal.absolute = nil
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
func (f *FocusScope) LayerTree() (*Node, []LayerPose) {
	if f.modal == nil {
		return f.Root, nil
	}
	if f.popover && f.anchor != nil {
		b := f.anchor.Bounds
		_, h := f.modal.preferred()
		v := f.Root.Bounds
		p := behavior.PositionPopup(behavior.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H}, behavior.Point{X: b.W, Y: h}, behavior.Rect{X: v.X, Y: v.Y, W: v.W, H: v.H}, behavior.PositionOptions{Side: behavior.SideBottom, Align: behavior.AlignStart, Gap: 4, Padding: 8})
		f.modal.absolute = &Rect{X: p.Rect.X, Y: p.Rect.Y, W: p.Rect.W, H: p.Rect.H}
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
		b := c.Root.Bounds
		if contains(root, c.Root) && x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H {
			return c
		}
	}
	return nil
}
func (f *FocusScope) cancelDrag() {
	if c := f.dragging; c != nil {
		c.drag.Cancel()
		if c.dragCancel != nil {
			c.dragCancel()
		}
		f.dragging = nil
	}
}
func (f *FocusScope) Handle(e ControlInput) bool {
	root, _ := f.active()
	if c := f.dragging; c != nil && (!contains(root, c.Root) || c.state.Disabled) {
		f.cancelDrag()
	}
	if f.Focused != nil && (!contains(root, f.Focused.Root) || f.Focused.state.Disabled) {
		f.Focus(nil, false)
	}
	switch e.Kind {
	case 8:
		f.cancelDrag()
		f.Focus(nil, false)
		return true
	case 7: // native primary button down; slider opts in to drag capture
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
		if e.Key == 27 && f.dragging != nil {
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
func Disclosure(s *Scope, label string, opened *Signal[bool], content *Node, opts ControlOptions) (*Control, *Node) {
	c := ActionButton(s, label, func() { opened.Update(func(v bool) bool { return !v }) }, opts)
	c.semantics.Role = "disclosure"
	wrapper := Box("gap-2", c.Root)
	s.Effect(func(r Read) {
		v := opened.Get(r)
		c.state.Open = v
		c.refresh()
		c.Root.Label = label
		if v {
			wrapper.Children = []*Node{c.Root, content}
		} else {
			wrapper.Children = []*Node{c.Root}
		}
	})
	return c, wrapper
}

// ChoiceButton reflects an externally controlled selection. Used for segmented tabs.
func ChoiceButton(s *Scope, label, choice string, selection *Signal[string], opts ControlOptions) *Control {
	c := ActionButton(s, label, func() { selection.Set(choice) }, opts)
	c.semantics.Role = "tab"
	c.group = selection
	c.groupKey = choice
	c.groupSelect = true
	s.Effect(func(r Read) { c.state.Checked = selection.Get(r) == choice; c.refresh() })
	return c
}

// Overlay owns a portal-like native layer and its separate tab sequence. This
// first version is a single modal (no stacked dialog/popover nesting).
type Overlay struct {
	Root     *Node
	Controls []*Control
}

func (o Overlay) Open(f *FocusScope, onClose func()) {
	if f == nil || f.OverlayOpen() {
		return
	}
	f.onClose = onClose
	f.ShowOverlay(o.Root, o.Controls...)
}
func Dialog(title, description string, buttons ...*Control) Overlay {
	nodes := []*Node{Text(title, "text-xl font-semibold text-zinc-950"), Text(description, "text-sm text-zinc-500")}
	var actions []*Node
	for _, c := range buttons {
		actions = append(actions, c.Root)
	}
	nodes = append(nodes, Box("flex-row items-center justify-end gap-2", actions...))
	return Overlay{Box("items-center justify-center", Box("w-[420px] bg-white rounded-xl border border-zinc-300 p-6 gap-4", nodes...)), buttons}
}

type SelectControl struct {
	*Control
	Popup Overlay
}

// Select is a controlled choice popup; the popup is modal in this MVP.
func Select(s *Scope, label string, value *Signal[string], items []string, focus func() *FocusScope, opts ControlOptions) *SelectControl {
	sc := &SelectControl{}
	labelNode := Text("", "")
	chevron := Icon("voa/chevron-down", "")
	trigger := Box("", labelNode, chevron)
	sc.Control = &Control{Root: trigger, semantics: Semantics{Role: "select", Name: label}}
	sc.activate = func(float64, float64) {
		f := focus()
		if f == nil || f.OverlayOpen() {
			return
		}
		sc.state.Open = true
		sc.refresh()
		f.ShowAnchored(sc.Root, sc.Popup.Root, sc.Popup.Controls, func() { sc.state.Open = false; sc.refresh() })
	}
	sc.key = func(e ControlInput) bool { return checkKey(sc.Control, e) }
	attach(s, sc.Control, opts, map[string]slot{
		"root":      {trigger, "h-9 px-3 flex-row items-center justify-between gap-2", "bg-white border border-zinc-300 rounded-lg hover:bg-zinc-50 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100"},
		"label":     {labelNode, "text-sm", "text-zinc-950 disabled:text-zinc-400"},
		"indicator": {chevron, "size-4", "text-zinc-500 disabled:text-zinc-400"},
	}, nil)
	var rows []*Node
	for _, item := range items {
		option := item
		b := ActionButton(s, option, func() { value.Set(option); focus().CloseOverlay() }, ControlOptions{Styles: Styles{Instance: Classes{"root": "bg-white text-zinc-950 border-zinc-300 hover:bg-zinc-100 checked:bg-zinc-100 checked:border-zinc-500"}}})
		b.semantics.Role = "option"
		b.group = sc
		b.groupKey = option
		s.Effect(func(r Read) { b.state.Checked = value.Get(r) == option; b.refresh() })
		sc.Popup.Controls = append(sc.Popup.Controls, b)
		rows = append(rows, b.Root)
	}
	cancel := ActionButton(s, "Cancel", func() { focus().CloseOverlay() }, ControlOptions{Styles: Styles{Instance: Classes{"root": "bg-zinc-100 text-zinc-950 border-zinc-100 hover:bg-zinc-200"}}})
	rows = append(rows, cancel.Root)
	sc.Popup.Controls = append(sc.Popup.Controls, cancel)
	sc.Popup.Root = Box("bg-white rounded-lg border border-zinc-300 p-1 gap-1", rows...)
	s.Effect(func(r Read) { v := value.Get(r); labelNode.Label = v; sc.semantics.Value = v })
	return sc
}
