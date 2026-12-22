package behavior

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

// PartState contains semantic metadata for adapters, not platform accessibility APIs.
type PartState struct {
	Role, Name, Description, Value                      string
	Hidden, Disabled, Focused, Expanded, Checked, Mixed bool
}

// OpenAttributes derives part state for an expanded or collapsed control.
func OpenAttributes(open bool) PartState { return PartState{Expanded: open} }

// CheckedAttributes derives part state for checked, unchecked and mixed controls.
func CheckedAttributes(checked, mixed bool) PartState {
	return PartState{Checked: checked, Mixed: mixed}
}

// IDPart encodes a value for use in a component identifier.
func IDPart(value string) string { return "v-" + base64.RawURLEncoding.EncodeToString([]byte(value)) }

// SlotSpec defines when a named part exists and how state maps to its output.
type SlotSpec[S any] struct {
	Name      string
	Present   func(S) bool
	Semantics func(S) PartState
	Select    func(S) any
	Live      func(S) any
	Direct    func(S) any
}

// PrimitiveAction maps a named action and its arguments to a state transition.
type PrimitiveAction[S any] struct {
	Name   string
	Reduce func(S, json.RawMessage, ChangeDetails) (S, error)
}

// PrimitiveDefinition declares initial state, named slots and supported actions.
type PrimitiveDefinition[S any] struct {
	Name    string
	Initial S
	Slots   []SlotSpec[S]
	Actions []PrimitiveAction[S]
}

// SlotSnapshot captures the presence and output of one named part.
type SlotSnapshot struct {
	Name                 string
	Present              bool
	Semantics            PartState
	Render, Live, Direct any
}

// SlotUpdate identifies which outputs of a slot changed.
type SlotUpdate struct {
	Slot                                      SlotSnapshot
	RenderChanged, LiveChanged, DirectChanged bool
}

// BoundPart associates a named part and key with a host handle.
type BoundPart struct {
	Name, Key string
	Handle    any
}
type partBinding struct {
	part    BoundPart
	cleanup func()
}
type slotObserver struct {
	active bool
	fn     func(SlotUpdate)
}

// Primitive owns the state and bindings of a behavior defined by named slots and actions.
type Primitive[S any] struct {
	state          S
	def            PrimitiveDefinition[S]
	watchers       map[string][]*slotObserver
	bindings       []*partBinding
	disposed, busy bool
}

// ErrDisposed signals an operation on a disposed primitive.
var ErrDisposed = errors.New("behavior disposed")

// ErrActionUnknown signals an action absent from the primitive definition.
var ErrActionUnknown = errors.New("unknown behavior action")

// DefinePrimitive validates the definition and initializes its state and slots.
func DefinePrimitive[S any](def PrimitiveDefinition[S]) (*Primitive[S], error) {
	if def.Name == "" {
		return nil, errors.New("primitive name is required")
	}
	seen := map[string]bool{}
	for _, s := range def.Slots {
		if s.Name == "" || seen[s.Name] {
			return nil, fmt.Errorf("invalid or duplicate slot %q", s.Name)
		}
		seen[s.Name] = true
	}
	seen = map[string]bool{}
	for _, a := range def.Actions {
		if a.Name == "" || seen[a.Name] || a.Reduce == nil {
			return nil, fmt.Errorf("invalid or duplicate action %q", a.Name)
		}
		seen[a.Name] = true
	}
	def.Slots = append([]SlotSpec[S](nil), def.Slots...)
	def.Actions = append([]PrimitiveAction[S](nil), def.Actions...)
	return &Primitive[S]{state: def.Initial, def: def, watchers: map[string][]*slotObserver{}}, nil
}
func (p *Primitive[S]) State() S { return p.state }
func snapshotSlot[S any](s SlotSpec[S], v S) SlotSnapshot {
	n := SlotSnapshot{Name: s.Name, Present: s.Present == nil || s.Present(v)}
	if s.Semantics != nil {
		n.Semantics = s.Semantics(v)
	}
	if !n.Present {
		n.Semantics.Hidden = true
	}
	if s.Select != nil {
		n.Render = s.Select(v)
	}
	if s.Live != nil {
		n.Live = s.Live(v)
	}
	if s.Direct != nil {
		n.Direct = s.Direct(v)
	}
	return n
}
func (p *Primitive[S]) Slots() []SlotSnapshot {
	if p.disposed {
		return nil
	}
	out := make([]SlotSnapshot, 0, len(p.def.Slots))
	for _, s := range p.def.Slots {
		out = append(out, snapshotSlot(s, p.state))
	}
	return out
}
func (p *Primitive[S]) Set(value S) error {
	if p.disposed {
		return ErrDisposed
	}
	if p.busy {
		return errors.New("reentrant primitive state change")
	}
	p.busy = true
	defer func() { p.busy = false }()
	old := p.state
	p.state = value
	for _, s := range p.def.Slots {
		a, b := snapshotSlot(s, old), snapshotSlot(s, value)
		upd := SlotUpdate{Slot: b, RenderChanged: a.Present != b.Present || a.Semantics != b.Semantics || !reflect.DeepEqual(a.Render, b.Render), LiveChanged: !reflect.DeepEqual(a.Live, b.Live), DirectChanged: !reflect.DeepEqual(a.Direct, b.Direct)}
		if !b.Present {
			p.removeSlot(s.Name)
		}
		if upd.RenderChanged || upd.LiveChanged || upd.DirectChanged {
			for _, w := range append([]*slotObserver(nil), p.watchers[s.Name]...) {
				if w.active {
					w.fn(upd)
				}
			}
		}
	}
	return nil
}
func (p *Primitive[S]) Act(name string, args json.RawMessage, details ChangeDetails) error {
	if p.disposed {
		return ErrDisposed
	}
	if p.busy {
		return errors.New("reentrant primitive action")
	}
	for _, a := range p.def.Actions {
		if a.Name == name {
			p.busy = true
			v, e := func() (S, error) { defer func() { p.busy = false }(); return a.Reduce(p.state, args, details) }()
			if e != nil {
				return e
			}
			return p.Set(v)
		}
	}
	return ErrActionUnknown
}
func (p *Primitive[S]) WatchSlot(name string, fn func(SlotUpdate)) (func(), error) {
	if p.disposed {
		return nil, ErrDisposed
	}
	for _, s := range p.def.Slots {
		if s.Name == name && fn != nil {
			w := &slotObserver{active: true, fn: fn}
			p.watchers[name] = append(p.watchers[name], w)
			return func() {
				w.active = false
				w.fn = nil
				ws := p.watchers[name]
				for i, x := range ws {
					if w == x {
						p.watchers[name] = append(ws[:i], ws[i+1:]...)
						break
					}
				}
			}, nil
		}
	}
	return nil, errors.New("unknown slot or nil observer")
}
func (p *Primitive[S]) BindPart(name, key string, handle any, cleanup func()) (func(), error) {
	if p.disposed {
		return nil, ErrDisposed
	}
	found := false
	for _, s := range p.Slots() {
		if s.Name == name && s.Present {
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New("slot not present")
	}
	for _, b := range p.bindings {
		if b.part.Name == name && b.part.Key == key {
			return nil, errors.New("duplicate bound part")
		}
	}
	b := &partBinding{part: BoundPart{Name: name, Key: key, Handle: handle}, cleanup: cleanup}
	p.bindings = append(p.bindings, b)
	return func() { p.removePart(b) }, nil
}
func (p *Primitive[S]) removePart(b *partBinding) {
	for i, x := range p.bindings {
		if x == b {
			p.bindings = append(p.bindings[:i], p.bindings[i+1:]...)
			if b.cleanup != nil {
				b.cleanup()
				b.cleanup = nil
			}
			break
		}
	}
}
func (p *Primitive[S]) removeSlot(name string) {
	for _, b := range append([]*partBinding(nil), p.bindings...) {
		if b.part.Name == name {
			p.removePart(b)
		}
	}
}
func (p *Primitive[S]) Elements() []BoundPart {
	out := make([]BoundPart, 0, len(p.bindings))
	for _, b := range p.bindings {
		out = append(out, b.part)
	}
	return out
}
func (p *Primitive[S]) Dispose() {
	if p.disposed {
		return
	}
	p.disposed = true
	for _, b := range append([]*partBinding(nil), p.bindings...) {
		p.removePart(b)
	}
	p.watchers = nil
}

// ElementOf resolves an exact bound slot/key without guessing by current index.
func (p *Primitive[S]) ElementOf(name, key string) (BoundPart, bool) {
	if p.disposed {
		return BoundPart{}, false
	}
	for _, b := range p.bindings {
		if b.part.Name == name && b.part.Key == key {
			return b.part, true
		}
	}
	return BoundPart{}, false
}
