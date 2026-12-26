package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

// ControlInput carries native input into the control dispatch path.
type ControlInput = scene.ControlInput

// PointerType identifies the source of a native pointer contact.
type PointerType = scene.PointerType

const (
	// PointerMouse is a mouse or trackpad.
	PointerMouse = scene.PointerMouse
	// PointerTouch is a touchscreen contact.
	PointerTouch = scene.PointerTouch
	// PointerPen is a stylus contact.
	PointerPen = scene.PointerPen
)

// Semantics describes a control's role, accessible name, value and interaction state.
type Semantics struct {
	Role, Name, Value                                                string
	Checked, Indeterminate, Disabled, Focused, Expanded, Highlighted bool
}

// Control combines a view subtree with focus, activation and accessibility behavior.
type Control struct {
	Root         *Node
	state        ControlState
	semantics    Semantics
	update       func()
	activate     func(float64, float64)
	key          func(ControlInput) bool
	text         func(string) bool
	editor       *editorClipboard
	focus        func(bool)
	group        any
	groupKey     string
	groupSelect  bool
	drag         *behavior.Drag
	dragStart    func()
	dragCancel   func()
	beforeAction func(*behavior.ChangeDetails)
	revision     uint64
	rangeSet     func(int)
	rangeValue   func() int
}

// Semantics returns the current accessibility state of the control.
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

// Activate invokes the control's activation handler when enabled.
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

// ControlOptions configures shared control styles and reactive interaction flags.
type ControlOptions struct {
	Styles Styles
	// Font projects root typography after interaction-dependent slot styles.
	Font          *Signal[style.FontSelection]
	Disabled      *Signal[bool]
	Indeterminate *Signal[bool] // checkbox only
	BeforeAction  func(*behavior.ChangeDetails)
	// AllowIMESurrounding explicitly permits sending bounded committed text to
	// a platform input method. Leave false for private or sensitive editors.
	AllowIMESurrounding bool
}

func attach(s *Scope, c *Control, opts ControlOptions, slots map[string]slot, read func(Read)) *Control {
	c.beforeAction = opts.BeforeAction
	c.update = func() {
		styleSlots(c.state, slots, opts.Styles)
		if opts.Font != nil {
			font := opts.Font.Peek()
			c.Root.Style.FontFamily, c.Root.Style.FontVariations = font.Family, font.Variations
		}
	}
	s.Effect(func(r Read) {
		if opts.Font != nil {
			opts.Font.Get(r)
		}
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
