//go:build !android && (linux || (windows && amd64))

package platform

/*
#cgo nativeonly CFLAGS: -DVOA_NATIVE_ONLY
#cgo !legacysdl,!sdl3gpu CFLAGS: -DVOA_NATIVE_ONLY
#cgo LDFLAGS: -lcairo -lharfbuzz -lrsvg-2 -lgobject-2.0 -lm
#cgo windows LDFLAGS: -lfontconfig
#include "native.h"
*/
import "C"
import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"github.com/Maxiviper117/voa/internal/scene"
	"runtime"
)

// Window owns its platform host and rendering resources on the calling OS thread.
type Window struct {
	legacyWindow
	directAtlas       *AtlasRenderer
	state             *presentation
	host              windowHost
	hostErr           error
	dropPolicy        []scene.DropZone
	clipboardResults  []ControlInput
	closed            bool
	frameWake         *FrameWake
	cpuPresent        *cpuPresentation
	vulkan            *vulkan.Driver
	nativeCPUFallback bool
	metrics           DisplayMetrics
	metricsDirty      bool
	fixtureScale      float64
	logicalInput      bool
	surface           *C.cairo_surface_t
	c                 *C.cairo_t
	Width, Height     int
	accelerated       bool
}

const pixelFormat = 372645892

// Open opens a native window using the software rendering path.
func Open(title string, width, height int) (*Window, error) {
	return OpenBackend(title, width, height, false)
}

// Close releases the window and its native drawing resources.
func (n *Window) Close() {
	if n.closed {
		return
	}
	n.closed = true
	if n.directAtlas != nil {
		n.directAtlas.Close()
		n.directAtlas = nil
	}
	n.stopWatch()
	if n.frameWake != nil {
		n.frameWake.stop()
	}
	if n.vulkan != nil {
		n.vulkan.Close()
		n.vulkan = nil
	}
	if n.cpuPresent != nil {
		n.cpuPresent.target.close()
		n.cpuPresent = nil
	}
	if n.host == nil {
		n.stopLegacyText()
	}
	if n.c != nil {
		C.cairo_destroy(n.c)
	}
	if n.surface != nil {
		C.cairo_surface_destroy(n.surface)
	}

	if n.host != nil {
		n.host.close()
		n.host = nil
	} else {
		n.closeLegacyWindow()
	}
	runtime.UnlockOSThread()
}

// RefreshRate returns the current display frequency in Hz or zero when unavailable.
func (n *Window) RefreshRate() int {
	if n.host != nil {
		return n.host.refresh()
	}
	return n.legacyRefreshRate()
}

// The caller holds the OS thread lock. Both host and target are transferred,
// including on error. The real native path never initializes SDL.
func pairNativeHost(h windowHost, target cpuSurface, policy Renderer) (*Window, *AtlasRenderer, error) {
	w := &Window{host: h, cpuPresent: &cpuPresentation{target: target}, state: &presentation{policy: policy}}
	m, ok := w.queryMetrics()
	if !ok {
		w.Close()
		return nil, nil, fmt.Errorf("native host metrics unavailable")
	}
	w.setMetrics(m)
	w.surface = C.cairo_image_surface_create(0, 1, 1)
	w.c = C.cairo_create(w.surface)
	a, err := NewAtlasRenderer(w)
	if err == nil && !a.OwnCPU() {
		err = a.UseOwnCPU()
	}
	if err != nil {
		if a != nil {
			a.Close()
		}
		w.Close()
		return nil, nil, err
	}
	return w, a, nil
}

// Cursor is a platform-independent system pointer shape.
type Cursor uint8

const (
	// CursorDefault is the standard arrow.
	CursorDefault Cursor = iota
	// CursorText indicates text selection.
	CursorText
	// CursorWait indicates a blocked operation.
	CursorWait
	// CursorCrosshair indicates precision targeting.
	CursorCrosshair
	// CursorProgress indicates background work.
	CursorProgress
	// CursorNWSE indicates diagonal resize.
	CursorNWSE
	// CursorNESW indicates the opposite diagonal resize.
	CursorNESW
	// CursorHorizontal indicates horizontal resize.
	CursorHorizontal
	// CursorVertical indicates vertical resize.
	CursorVertical
	// CursorMove indicates a movable object.
	CursorMove
	// CursorForbidden indicates an unavailable action.
	CursorForbidden
	// CursorHand indicates an interactive link or control.
	CursorHand
)

// SetCursor selects a system cursor on the render owner thread.
func (n *Window) SetCursor(shape Cursor) error {
	if n.closed || shape > CursorHand {
		return fmt.Errorf("invalid cursor or closed window")
	}
	if n.host != nil {
		if !n.host.setCursor(shape) {
			return fmt.Errorf("native cursor unavailable")
		}
		return nil
	}
	return n.setLegacyCursor(shape)
}
