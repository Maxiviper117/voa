package unified

import (
	"github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/ui"
)

type Renderer = render.Renderer
type Presented = render.Presented

func NewRenderer(w *ui.Window, a *ui.AtlasRenderer) *Renderer { return render.NewRenderer(w, a) }
