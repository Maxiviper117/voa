package app

import (
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/ui"
)

// DropFormat selects which external copy operations a drop zone accepts.
type DropFormat = scene.DropFormat

const (
	// DropText accepts plain text only.
	DropText = scene.DropText
	// DropFiles accepts local path names, not file contents.
	DropFiles = scene.DropFiles
)

// Dropped contains inert text or local file path names from an explicit drop.
// Applications decide whether to read paths with their own authorized effects.
type Dropped struct {
	Format DropFormat
	Text   string
	Files  []string
}

type dropBinding[Msg any] struct {
	owner     Mount
	node      *ui.Node
	formats   DropFormat
	id, since uint64
	action    func(Dropped) Msg
}

// DropTarget binds a typed external drop callback to a visible node in a view.
// Give a target a new key when its semantic meaning changes. For feature
// instances use DropTargetAt, which additionally detects retired mounts.
func (v *View[Msg]) DropTarget(key string, node *ui.Node, formats DropFormat, onDrop func(Dropped) Msg) *ui.Node {
	return v.DropTargetAt(Root(), key, node, formats, onDrop)
}

// DropTargetAt scopes a drop target to an exact mounted feature instance.
func (v *View[Msg]) DropTargetAt(owner Mount, key string, node *ui.Node, formats DropFormat, onDrop func(Dropped) Msg) *ui.Node {
	if key == "" || node == nil || !scene.ValidDropFormat(formats) || onDrop == nil {
		panic("invalid drop target")
	}
	if v.drops == nil {
		v.drops = map[string]dropBinding[Msg]{}
	}
	if _, ok := v.drops[key]; ok {
		panic("duplicate drop target: " + key)
	}
	v.drops[key] = dropBinding[Msg]{owner: owner, node: node, formats: formats, action: onDrop}
	return node
}
