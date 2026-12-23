// Package scene defines renderer-neutral snapshots. Once published, callers must
// treat snapshots and their child slices as immutable.
package scene

import "github.com/Maxiviper117/voa/style"

type KeyRef struct {
	ID    int
	Epoch uint64
}
type Binding struct {
	Key    string
	Action string
	Target KeyRef
	Row    bool
}
type SceneNode struct {
	Key, Kind, Class, Label string
	Style                   style.Style
	Caret                   int
	Binding                 Binding
	Children                []SceneNode
}
type Scene struct {
	Revision      uint64
	Width, Height int
	Focus         KeyRef
	FocusToken    uint64
	Root          SceneNode
}
