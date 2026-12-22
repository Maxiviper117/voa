package platform

import (
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

// Node is the retained scene element consumed by the native drawing backend.
type Node = scene.Node

// Rect expresses layout bounds in the platform drawing code.
type Rect = scene.Rect

// Color is the packed style color used by native drawing operations.
type Color = style.Color

func namedColor(name string) Color { c, _ := style.NamedColor(name); return c }
