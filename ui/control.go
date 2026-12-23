package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/platform"
)

type ControlInput = platform.ControlInput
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
