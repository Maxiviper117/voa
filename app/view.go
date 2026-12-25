package app

import "github.com/Maxiviper117/voa/ui"

// View associates actions with immutable messages. Callbacks remain on the actor.
type View[Msg any] struct {
	bindings   map[*ui.Node]ui.Binding
	actions    map[string]Msg
	identity   map[string]identity
	focus      ui.KeyRef
	token      uint64
	navigation map[string]Msg
	edit       func(string, bool) Msg
	drops      map[string]dropBinding[Msg]
}

// Action binds a stable semantic identifier. Change the identifier when a
// target is replaced. Native events always carry the displayed revision.
func (v *View[Msg]) Action(key string, node *ui.Node, msg Msg) *ui.Node {
	if _, dup := v.actions[key]; dup || key == "" || key == "text" || key == "backspace" || key == "left" || key == "right" || key == "tab" {
		panic("invalid or duplicate action: " + key)
	}
	v.actions[key] = msg
	v.identity[key] = identity{}
	b := v.bindings[node]
	b.Action = key
	b.Key = key
	v.bindings[node] = b
	return node
}

type identity struct {
	owner Mount
	since uint64
}

// ActionAt associates input with an exact feature instance. Reusing a label
// on a remounted feature never transfers a pending click to the new instance.
func (v *View[Msg]) ActionAt(owner Mount, key string, node *ui.Node, msg Msg) *ui.Node {
	v.Action(key, node, msg)
	v.identity[key] = identity{owner: owner}
	return node
}

// Key gives a node a stable scene key independently of its input action.
func (v *View[Msg]) Key(key string, node *ui.Node) *ui.Node {
	if key == "" {
		panic("empty scene key")
	}
	b := v.bindings[node]
	b.Key = key
	v.bindings[node] = b
	return node
}

// Row marks a keyed, independently animated layout root.
func (v *View[Msg]) Row(key string, node *ui.Node) *ui.Node {
	b := v.bindings[node]
	b.Key = key
	b.Row = true
	v.bindings[node] = b
	return node
}

// Focus maps text and deletion to a typed message for a specific focus session.
func (v *View[Msg]) Focus(target ui.KeyRef, token uint64, edit func(text string, backspace bool) Msg) {
	v.focus = target
	v.token = token
	v.edit = edit
}

// Navigation binds Tab and caret movement to the current focus session.
func (v *View[Msg]) Navigation(tab, left, right Msg) {
	v.navigation = map[string]Msg{"tab": tab, "left": left, "right": right}
}
