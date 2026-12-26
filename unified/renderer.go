//go:build !android && (linux || (windows && amd64))

package unified

import (
	"github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/ui"
)

// Renderer mounts application scenes and draws them on the render thread.
type Renderer = render.Renderer

// Presented records the hit regions and focus of a displayed frame.
type Presented = render.Presented

// NewRenderer binds the render loop to a native window and its atlas.
func NewRenderer(w *ui.Window, a *ui.AtlasRenderer) *Renderer { return render.NewRenderer(w, a) }
