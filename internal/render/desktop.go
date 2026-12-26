//go:build !android && (linux || (windows && amd64))

package render

import (
	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/platform"
)

type desktopAccess struct {
	Window *platform.Window
	Atlas  *platform.AtlasRenderer
}

// NewRenderer binds a native desktop window and atlas. Low-level desktop
// fixture fields remain available; the actual scene consumer uses the common
// hosted contracts just like Android.
func NewRenderer(w *platform.Window, a *platform.AtlasRenderer) *Renderer {
	var hw nativehost.Window
	var ha nativehost.Painter
	if w != nil {
		hw = w
	}
	if a != nil {
		ha = a
	}
	r := NewHostedRenderer(hw, ha)
	r.desktopAccess = desktopAccess{w, a}
	return r
}
