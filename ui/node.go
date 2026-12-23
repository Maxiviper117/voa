package ui

import (
	"github.com/Maxiviper117/voa/internal/layout"
	"github.com/Maxiviper117/voa/internal/scene"
)

// Rect expresses view bounds as an origin and size.
type Rect = layout.Rect

// Node represents a retained element in a composed view.
type Node = scene.Node

func makeNode(kind, label, class string, children ...*Node) *Node {
	return scene.MakeNode(kind, label, class, children...)
}

// Box arranges child nodes according to the supplied utility classes.
func Box(class string, children ...*Node) *Node { return scene.Box(class, children...) }

// Text creates a styled text label.
func Text(label, class string) *Node { return scene.Text(label, class) }

// Button creates a labeled node with a click action.
func Button(label, class string, action func()) *Node { return scene.Button(label, class, action) }

// Icon is a monochrome vector symbol, independent of font glyphs.
func Icon(name, class string) *Node {
	switch name {
	case "check", "search", "bolt", "grid", "folder", "plus":
	default:
		if iconSVG(name) == "" {
			panic("unknown icon " + name)
		}
	}
	return scene.MakeNode("icon", name, class)
}
