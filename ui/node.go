package ui

import (
	"github.com/Maxiviper117/voa/internal/layout"
	"github.com/Maxiviper117/voa/internal/scene"
)

type Rect = layout.Rect
type Node = scene.Node

func makeNode(kind, label, class string, children ...*Node) *Node {
	return scene.MakeNode(kind, label, class, children...)
}
func Box(class string, children ...*Node) *Node       { return scene.Box(class, children...) }
func Text(label, class string) *Node                  { return scene.Text(label, class) }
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
