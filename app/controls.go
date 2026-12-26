package app

import (
	"fmt"
	engine "github.com/Maxiviper117/voa/internal/render"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/signal"
	"github.com/Maxiviper117/voa/ui"
)

// Controls mounts a retained focus scope once per program instance. Control
// callbacks run synchronously during Handle. The zero message should preserve
// the model when only focus, hover or another local visual state changed.
type Controls[M, Msg any] struct {
	Scope          *ui.Scope
	initial        M
	rt             *ui.Runtime
	focus          *ui.FocusScope
	root           *ui.Node
	project        []func(M) func()
	messages       []Msg
	handling       bool
	since, lastSeq uint64
	identity       ui.InputIdentity
	drops          map[string]dropBinding[Msg]
	accessibility  map[*ui.Control]uint64
	nextAccessible uint64
}

// Send records a typed intent after the control's behavior validation.
func (c *Controls[M, Msg]) Send(msg Msg) {
	if !c.handling || len(c.messages) >= maxCommands {
		panic("control intent outside input dispatch or over capacity")
	}
	c.messages = append(c.messages, msg)
}

// BindControl supplies a controlled primitive value. Writes request a typed
// transition. Only the actor projects the next value into the control.
func BindControl[M, Msg any, T comparable](c *Controls[M, Msg], read func(M) T, change func(T) Msg) *ui.Signal[T] {
	value, set := signal.Controlled(c.Scope.Scope, read(c.initial), func(v T) { c.Send(change(v)) })
	c.project = append(c.project, func(m M) func() { v := read(m); return func() { set(v) } })
	return value
}

func (c *Controls[M, Msg]) view(v *View[Msg], m M) *ui.Node {
	changes := make([]func(), len(c.project))
	for i, pick := range c.project {
		changes[i] = pick(m)
	}
	c.rt.Batch(func() {
		for _, apply := range changes {
			apply()
		}
	})
	c.focus.SyncIME()
	root, poses := c.focus.LayerTree()
	for _, control := range c.focus.Controls {
		if name := control.Semantics().Name; name != "" {
			v.bindings[control.Root] = ui.Binding{Action: name}
		}
	}
	// IDs are actor-owned and never reused. A removed control loses its
	// identity even if an equivalent control subsequently appears.
	active := make(map[*ui.Control]uint64)
	for _, control := range c.focus.AccessibilitySwitches() {
		id := c.accessibility[control]
		if id == 0 {
			c.nextAccessible++
			id = c.nextAccessible
		}
		active[control] = id
		semantic := control.Semantics()
		binding := v.bindings[control.Root]
		binding.Accessible = scene.AccessibleSwitch{ID: id, Name: semantic.Name, Checked: semantic.Checked, Disabled: semantic.Disabled}
		v.bindings[control.Root] = binding
	}
	c.accessibility = active
	for i, pose := range poses {
		v.bindings[pose.Node] = ui.Binding{Key: fmt.Sprintf("overlay-%d", i), Row: true, Opacity: pose.Opacity}
	}
	for key, d := range c.drops {
		if c.focus.DropEligible(d.node) {
			v.DropTarget(key, d.node, d.formats, d.action)
		}
	}
	c.root = root
	return root
}

func walk(n *ui.Node, f func(*ui.Node)) {
	f(n)
	for _, child := range n.Children {
		walk(child, f)
	}
}

func controlEvent(r *engine.Renderer, input ui.ControlInput) transport.Event {
	frame := &scene.ControlFrame{Input: input}
	walk(r.Tree.Root, func(n *ui.Node) { frame.Bounds = append(frame.Bounds, r.Metrics().LogicalRect(n.Bounds)) })
	return transport.Event{Revision: r.Displayed.Revision, Control: frame}
}
