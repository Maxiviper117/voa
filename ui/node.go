package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type Color uint32
type Style struct {
	Row, Center, Grow, Border, Bold, Mono, Stack            bool
	W, H, Gap, PX, PY, Radius, Size, BorderWidth, RingWidth float64
	BG, FG, Stroke, RingColor                               Color
	Justify                                                 string
}

var colors = map[string]Color{
	"slate-950": 0x020617, "slate-900": 0x0f172a, "slate-800": 0x1e293b, "slate-700": 0x334155,
	"slate-600": 0x475569, "slate-500": 0x64748b, "slate-400": 0x94a3b8, "slate-300": 0xcbd5e1, "slate-100": 0xf1f5f9,
	"white": 0xffffff, "blue-600": 0x2563eb, "blue-500": 0x3b82f6, "red-600": 0xdc2626, "zinc-400": 0xa1a1aa, "zinc-800": 0x27272a, "zinc-900": 0x18181b, "zinc-50": 0xfafafa, "zinc-100": 0xf4f4f5, "zinc-200": 0xe4e4e7, "zinc-300": 0xd4d4d8, "zinc-500": 0x71717a, "zinc-600": 0x52525b, "zinc-700": 0x3f3f46, "zinc-950": 0x09090b, "indigo-600": 0x4f46e5, "indigo-500": 0x6366f1, "indigo-400": 0x818cf8, "indigo-300": 0xa5b4fc,
	"emerald-400": 0x34d399, "emerald-300": 0x6ee7b7, "cyan-400": 0x22d3ee,
}

func ParseClasses(class string) (Style, error) {
	s := Style{Size: 16, FG: colors["slate-100"], Stroke: colors["slate-700"]}
	for _, c := range strings.Fields(class) {
		switch c {
		case "stack":
			s.Stack = true
		case "flex":
			s.Row = true
		case "flex-col":
			s.Row = false
		case "flex-row":
			s.Row = true
		case "items-center":
			s.Center = true
		case "justify-between", "justify-start", "justify-center", "justify-end":
			s.Justify = c
		case "flex-1":
			s.Grow = true
		case "border", "border-1":
			s.Border = true
			s.BorderWidth = 1
		case "border-0":
			s.Border = false
			s.BorderWidth = 0
		case "border-2":
			s.Border = true
			s.BorderWidth = 2
		case "ring-0":
			s.RingWidth = 0
		case "ring-1":
			s.RingWidth = 1
		case "ring-2":
			s.RingWidth = 2
		case "bg-transparent":
			s.BG = 0
		case "rounded-none":
			s.Radius = 0
		case "font-normal":
			s.Bold = false
		case "font-semibold", "font-bold":
			s.Bold = true
		case "font-mono":
			s.Mono = true
		case "rounded":
			s.Radius = 4
		case "rounded-md":
			s.Radius = 6
		case "rounded-lg":
			s.Radius = 8
		case "rounded-xl":
			s.Radius = 12
		case "rounded-2xl":
			s.Radius = 16
		case "rounded-full":
			s.Radius = 1000
		case "text-xs":
			s.Size = 12
		case "text-sm":
			s.Size = 14
		case "text-base":
			s.Size = 16
		case "text-lg":
			s.Size = 18
		case "text-xl":
			s.Size = 20
		case "text-2xl":
			s.Size = 24
		case "text-3xl":
			s.Size = 30
		case "text-4xl":
			s.Size = 36
		case "text-5xl":
			s.Size = 48
		case "text-6xl":
			s.Size = 60
		default:
			parts := strings.SplitN(c, "-", 2)
			if len(parts) != 2 {
				return s, fmt.Errorf("unknown utility %q", c)
			}
			prefix, v := parts[0], parts[1]
			if prefix == "bg" || prefix == "text" || prefix == "border" || prefix == "ring" {
				col, ok := colors[v]
				if !ok {
					return s, fmt.Errorf("unsupported color %q", v)
				}
				switch prefix {
				case "bg":
					s.BG = col
				case "text":
					s.FG = col
				case "border":
					s.Stroke = col
				case "ring":
					s.RingColor = col
				}
				continue
			}
			var number float64
			var err error
			if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "px]") {
				number, err = strconv.ParseFloat(strings.TrimSuffix(strings.TrimPrefix(v, "["), "px]"), 64)
			} else {
				number, err = strconv.ParseFloat(v, 64)
				number *= 4
			}
			if err != nil || number < 0 || math.IsNaN(number) || math.IsInf(number, 0) {
				return s, fmt.Errorf("unsupported utility %q", c)
			}
			switch prefix {
			case "size":
				s.W = number
				s.H = number
			case "w":
				s.W = number
			case "h":
				s.H = number
			case "p":
				s.PX = number
				s.PY = number
			case "px":
				s.PX = number
			case "py":
				s.PY = number
			case "gap":
				s.Gap = number
			default:
				return s, fmt.Errorf("unknown utility %q", c)
			}
		}
	}
	return s, nil
}

type Rect struct{ X, Y, W, H float64 }
type Node struct {
	Label, Class  string
	Style         Style
	Children      []*Node
	Bounds        Rect
	action        func()
	kind          string
	bound         bool
	Caret         int
	measuredWidth float64
	absolute      *Rect // renderer-local anchored overlay geometry
}

func makeNode(kind, label, class string, children ...*Node) *Node {
	st, err := ParseClasses(class)
	if err != nil {
		panic(err)
	}
	return &Node{Label: label, Class: class, Style: st, Children: children, kind: kind, Caret: -1}
}
func Box(class string, children ...*Node) *Node { return makeNode("box", "", class, children...) }
func Text(label, class string) *Node            { return makeNode("text", label, class) }
func Button(label, class string, action func()) *Node {
	n := makeNode("button", label, class)
	n.action = action
	return n
}
func (n *Node) IsButton() bool { return n.kind == "button" }
func (n *Node) preferred() (w, h float64) {
	s := n.Style
	if n.kind != "box" {
		w = float64(len([]rune(n.Label)))*s.Size*.61 + 2*s.PX
		if n.measuredWidth > 0 {
			w = n.measuredWidth + 2*s.PX
		}
		h = s.Size*1.35 + 2*s.PY
	} else {
		for i, c := range n.Children {
			cw, ch := c.preferred()
			if s.Stack {
				w = math.Max(w, cw)
				h = math.Max(h, ch)
			} else if s.Row {
				w += cw
				if i > 0 {
					w += s.Gap
				}
				h = math.Max(h, ch)
			} else {
				h += ch
				if i > 0 {
					h += s.Gap
				}
				w = math.Max(w, cw)
			}
		}
		w += 2 * s.PX
		h += 2 * s.PY
	}
	if s.W > 0 {
		w = s.W
	}
	if s.H > 0 {
		h = s.H
	}
	return
}
func (n *Node) Layout(rect Rect) {
	if n.absolute != nil {
		rect = *n.absolute
	}
	n.Bounds = rect
	s := n.Style
	if len(n.Children) == 0 {
		return
	}
	if s.Stack {
		for _, c := range n.Children {
			c.Layout(rect)
		}
		return
	}
	x, y := rect.X+s.PX, rect.Y+s.PY
	w, h := math.Max(0, rect.W-2*s.PX), math.Max(0, rect.H-2*s.PY)
	main, cross := h, w
	if s.Row {
		main, cross = w, h
	}
	sizes := make([]float64, len(n.Children))
	crossSizes := make([]float64, len(n.Children))
	total := s.Gap * float64(len(sizes)-1)
	grow := 0
	for i, c := range n.Children {
		cw, ch := c.preferred()
		if s.Row {
			sizes[i], crossSizes[i] = cw, ch
		} else {
			sizes[i], crossSizes[i] = ch, cw
		}
		if c.Style.Grow {
			sizes[i] = 0
			grow++
		}
		total += sizes[i]
	}
	spare := math.Max(0, main-total)
	gap := s.Gap
	pos := 0.0
	if grow == 0 {
		switch s.Justify {
		case "justify-center":
			pos = spare / 2
		case "justify-end":
			pos = spare
		case "justify-between":
			if len(sizes) > 1 {
				gap += spare / float64(len(sizes)-1)
			}
		}
	}
	for i, c := range n.Children {
		m, cr := sizes[i], cross
		if c.Style.Grow {
			m = spare / float64(grow)
		}
		explicitCross := c.Style.W
		if s.Row {
			explicitCross = c.Style.H
		}
		if explicitCross > 0 {
			cr = math.Min(cross, explicitCross)
		} else if s.Center {
			cr = math.Min(cross, crossSizes[i])
		}
		offset := 0.0
		if s.Center {
			offset = (cross - cr) / 2
		}
		if s.Row {
			c.Layout(Rect{x + pos, y + offset, m, cr})
		} else {
			c.Layout(Rect{x + offset, y + pos, cr, m})
		}
		pos += m + gap
	}
}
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
	if n.action != nil {
		n.action()
		return true
	}
	return false
}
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

// Icon is a monochrome vector symbol, independent of font glyphs.
func Icon(name, class string) *Node {
	switch name {
	case "check", "search", "bolt", "grid", "folder", "plus":
	default:
		if iconSVG(name) == "" {
			panic("unknown icon " + name)
		}
	}
	return makeNode("icon", name, class)
}
