package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Mount is a capability for one instance. The zero value is the root.
type Mount struct{ path string }

// Root returns the permanent program scope.
func Root() Mount { return Mount{} }

// Tree is a persistent index. Carry it forward with the model, including
// when undoing edits. Never rewind its generation counter on undo.
type Tree struct {
	next    uint64
	parents map[Mount]Mount
	keys    map[slot]Mount
}

type slot struct {
	owner Mount
	key   string
}

// Live reports whether the entire ancestry still exists.
func (t Tree) Live(id Mount) bool { _, ok := t.parents[id]; return id == Root() || ok }

// Mount preserves identity on reorder and allocates a new generation on remount.
func (t Tree) Mount(parent Mount, key string) (Tree, Mount) {
	if !t.Live(parent) || key == "" {
		panic("invalid parent or child key")
	}
	address := slot{parent, key}
	if id, ok := t.keys[address]; ok {
		return t, id
	}
	t.next++
	id := Mount{fmt.Sprintf("%s/%d:%s@%d", parent.path, len(key), key, t.next)}
	t.parents = maps.Clone(t.parents)
	t.keys = maps.Clone(t.keys)
	if t.parents == nil {
		t.parents = map[Mount]Mount{}
		t.keys = map[slot]Mount{}
	}
	t.parents[id] = parent
	t.keys[address] = id
	return t, id
}

// Dispose invalidates the entire subtree before its worker contexts are canceled.
func (t Tree) Dispose(id Mount) Tree {
	if id == Root() {
		panic("root is retired by shutdown")
	}
	t.parents = maps.Clone(t.parents)
	t.keys = maps.Clone(t.keys)
	for address, m := range t.keys {
		if m == id || strings.HasPrefix(m.path, id.path+"/") {
			delete(t.keys, address)
			delete(t.parents, m)
		}
	}
	return t
}

// Addressed identifies a typed message captured at a specific child instance.
type Addressed[Msg any] struct {
	Parent, Child Mount
	Message       Msg
}

// Child pairs immutable props and local state with a stable instance.
type Child[P, M any] struct {
	ID    Mount
	Props P
	Model M
}

// Route checks both endpoints before executing a child reducer. Props are
// passed by value. A rejected callback cannot create a transition or a fact.
func Route[P, M, Msg, Out any](tree Tree, parent Mount, c Child[P, M], input Addressed[Msg], feature func(P) Feature[M, Msg, Out]) (Step[M, Msg, Out], bool) {
	actual, ok := tree.parents[c.ID]
	if !ok || parent != actual || input.Child != c.ID || input.Parent != parent {
		return Step[M, Msg, Out]{}, false
	}
	step := feature(c.Props).Update(c.Model, input.Message)
	step.commands = step.Commands()
	for i := range step.commands {
		owner := step.commands[i].Owner
		if owner == Root() {
			step.commands[i].Owner = c.ID
		} else if !tree.Live(owner) || !strings.HasPrefix(owner.path, c.ID.path+"/") {
			return Step[M, Msg, Out]{}, false
		}
	}
	step.source = c.ID
	step.parent = parent
	return step, true
}

type fact[Msg any] struct {
	target Mount
	msg    Msg
}

// Lift commits the child's transition as part of the parent model. Facts
// are addressed to the original parent and become deliverable only after
// publication, even if this transition also removes the child.
func Lift[M, Msg, Out, C, In, Event any](s Step[M, Msg, Out], child Step[C, In, Event], mapOutput func(Event) Msg, route ...func(Addressed[In]) Msg) Step[M, Msg, Out] {
	if child.source == Root() {
		panic("unrouted child")
	}
	s = s.Issue(child.commands...)
	s.facts = slices.Clip(s.facts)
	for _, pending := range child.facts {
		if len(route) != 1 {
			panic("nested output needs an enclosing route")
		}
		envelope := Addressed[In]{Parent: child.parent, Child: child.source, Message: pending.msg}
		s.facts = append(s.facts, fact[Msg]{pending.target, route[0](envelope)})
	}
	for _, event := range child.outputs {
		s.facts = append(s.facts, fact[Msg]{child.parent, mapOutput(event)})
	}
	return s
}
