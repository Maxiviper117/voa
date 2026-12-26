// Package scene defines renderer-neutral snapshots. Once published, callers must
// treat snapshots and their child slices as immutable.
package scene

import "github.com/Maxiviper117/voa/style"

// KeyRef pairs an item ID with an epoch to distinguish reused IDs.
type KeyRef struct {
	ID    int
	Epoch uint64
}

// Binding maps a scene key to an action and its target.
type Binding struct {
	Key         string
	Action      string
	Target      KeyRef
	Row         bool
	Opacity     float64           `json:",omitempty"`
	DropID      uint64            `json:",omitempty"`
	DropFormats DropFormat        `json:",omitempty"`
	Accessible  AccessibleControl `json:",omitzero"`
}

// SnapshotNode describes one element in a scene snapshot without live callbacks.
type SnapshotNode struct {
	Key, Kind, Class, Label      string
	Style                        style.Style
	Caret                        int
	IMESession                   uint64      `json:",omitempty"`
	IMEAcceptedSerial            uint64      `json:",omitempty"`
	IMERevision                  uint64      `json:",omitempty"`
	IMEGeneration                uint64      `json:",omitempty"`
	SelectionStart, SelectionEnd int         `json:",omitempty"`
	IMEPreedit                   *IMEPreedit `json:",omitempty"`
	AllowIMESurrounding          bool        `json:",omitempty"`
	Binding                      Binding
	Absolute                     *Rect   `json:",omitempty"`
	Scrollable                   bool    `json:",omitempty"`
	ScrollY                      float64 `json:",omitempty"`
	Children                     []SnapshotNode
}

// Scene captures the view, dimensions and input identity for one revision.
type Scene struct {
	Revision      uint64
	Width, Height int
	Focus         KeyRef
	FocusToken    uint64
	Root          SnapshotNode
}
