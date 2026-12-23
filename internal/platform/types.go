package platform

import (
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

type Node = scene.Node
type Rect = scene.Rect
type Color = style.Color

func namedColor(name string) Color { c, _ := style.NamedColor(name); return c }
