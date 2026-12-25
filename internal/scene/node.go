package scene

import (
	"github.com/Maxiviper117/voa/internal/layout"
	"github.com/Maxiviper117/voa/style"
)

// Rect describes a node's bounds in layout coordinates.
type Rect = layout.Rect

// Node is a retained element with layout, styling, children and optional interaction.
type Node struct {
	Label, Class                 string
	Style                        style.Style
	Children                     []*Node
	Bounds                       Rect
	Action                       func()
	Kind                         string
	Bound                        bool
	Caret                        int
	IMESession                   uint64 `json:",omitempty"`
	IMEAcceptedSerial            uint64 `json:",omitempty"`
	IMERevision                  uint64 `json:",omitempty"`
	IMEGeneration                uint64 `json:",omitempty"`
	SelectionStart, SelectionEnd int
	IMEPreedit                   *IMEPreedit `json:",omitempty"`
	AllowIMESurrounding          bool        `json:",omitempty"`
	MeasuredWidth                float64
	MeasuredHeight               float64
	Absolute                     *Rect // renderer-local anchored overlay geometry
	Scrollable                   bool
	ScrollY                      float64 // requested logical offset, clamped during layout
	Clip                         *Rect   // derived ancestor viewport, never exported
}

// MakeNode constructs an element and resolves its utility classes.
func MakeNode(kind, label, class string, children ...*Node) *Node {
	st, err := style.ParseClasses(class)
	if err != nil {
		panic(err)
	}
	return &Node{Label: label, Class: class, Style: st, Children: children, Kind: kind, Caret: -1}
}

// Box groups children in a styled layout container.
func Box(class string, children ...*Node) *Node { return MakeNode("box", "", class, children...) }

// Text creates a styled label node.
func Text(label, class string) *Node { return MakeNode("text", label, class) }

// Button creates a labeled node that invokes action on a click.
func Button(label, class string, action func()) *Node {
	n := MakeNode("button", label, class)
	n.Action = action
	return n
}

// IsButton reports whether the node represents a button.
func (n *Node) IsButton() bool { return n.Kind == "button" }

var nodeLayout = layout.Access[*Node]{
	Style:          func(n *Node) style.Style { return n.Style },
	Kind:           func(n *Node) string { return n.Kind },
	Label:          func(n *Node) string { return n.DisplayLabel() },
	MeasuredWidth:  func(n *Node) float64 { return n.MeasuredWidth },
	MeasuredHeight: func(n *Node) float64 { return n.MeasuredHeight },
	Children:       func(n *Node) []*Node { return n.Children },
	Absolute:       func(n *Node) *Rect { return n.Absolute },
	SetBounds:      func(n *Node, r Rect) { n.Bounds = r },
	ScrollY:        func(n *Node) (float64, bool) { return n.ScrollY, n.Scrollable },
}

// Preferred returns the width and height requested by the subtree.
func (n *Node) Preferred() (float64, float64) { return nodeLayout.Preferred(n) }

// Layout positions the subtree within the supplied bounds.
func (n *Node) Layout(r Rect) {
	nodeLayout.Layout(n, r)
	n.assignClip(nil)
}

// InnerBounds is the padded viewport of a node.
func (n *Node) InnerBounds() Rect {
	b, s := n.Bounds, n.Style
	return Rect{X: b.X + s.PX, Y: b.Y + s.PY, W: max(0, b.W-2*s.PX), H: max(0, b.H-2*s.PY)}
}

// Intersect returns the intersection of two rectangles.
func Intersect(a, b Rect) Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	return Rect{X: x, Y: y, W: max(0, min(a.X+a.W, b.X+b.W)-x), H: max(0, min(a.Y+a.H, b.Y+b.H)-y)}
}

func (n *Node) assignClip(clip *Rect) {
	n.Clip = clip
	if n.Scrollable {
		b := n.InnerBounds()
		if clip != nil {
			b = Intersect(b, *clip)
		}
		clip = &b
	}
	for _, c := range n.Children {
		c.assignClip(clip)
	}
}

// Click hit-tests the subtree and reports whether the click was handled.
func (n *Node) Click(x, y float64) bool {
	b := n.Bounds
	if x < b.X || y < b.Y || x >= b.X+b.W || y >= b.Y+b.H {
		return false
	}
	for _, c := range n.Children {
		if c.Click(x, y) {
			return true
		}
	}
	if n.Action != nil {
		n.Action()
		return true
	}
	return false
}

// Find returns the first node with the requested label or nil.
func (n *Node) Find(label string) *Node {
	if n.Label == label {
		return n
	}
	for _, c := range n.Children {
		if v := c.Find(label); v != nil {
			return v
		}
	}
	return nil
}
