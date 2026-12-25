//go:build linux && nativewayland

package platform

import (
	"fmt"
	"image"
	"runtime"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/wayland"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/internal/threadid"
)

// This first native Wayland adapter owns the window/presenter. Input protocol
// support is deliberately fail-closed until its dedicated slices land.
type waylandWindowHost struct {
	h              *wayland.Host
	owner          uint64
	input          []ControlInput
	requestedClose bool
}

func openWaylandRenderer(title string, w, h int, policy Renderer) (*Window, *AtlasRenderer, error) {
	if policy == GPU {
		return nil, nil, fmt.Errorf("native Wayland Vulkan WSI is not included yet")
	}
	runtime.LockOSThread()
	host, err := wayland.Open(title, w, h)
	if err != nil {
		runtime.UnlockOSThread()
		return nil, nil, err
	}
	return pairWayland(host, policy)
}
func pairWayland(h *wayland.Host, policy Renderer) (*Window, *AtlasRenderer, error) {
	host := &waylandWindowHost{h: h, owner: uint64(threadid.Current())}
	return pairNativeHost(host, &waylandCPUSurface{host: host}, policy)
}
func (h *waylandWindowHost) name() string { return "wayland" }
func (h *waylandWindowHost) metrics() (DisplayMetrics, bool) {
	m, ok := h.h.Metrics()
	if !ok {
		return DisplayMetrics{}, false
	}
	return NewDisplayMetrics(m.LogicalWidth, m.LogicalHeight, m.Width, m.Height, float64(m.Scale120)/120), true
}
func (h *waylandWindowHost) refresh() int              { m, _ := h.h.Metrics(); return m.Refresh }
func (h *waylandWindowHost) resize(w, height int) bool { return h.h.Resize(w, height) }
func (h *waylandWindowHost) pump() error               { return h.h.Pump(0) }
func (h *waylandWindowHost) poll(timeout int, latest bool) (ControlInput, error) {
	if err := h.h.Pump(0); err != nil {
		return ControlInput{}, err
	}
	next := func() (ControlInput, bool) {
		if h.closing() {
			return ControlInput{Kind: 1}, true
		}
		if h.h.TakeWake() {
			return ControlInput{Kind: 9}, true
		}
		if len(h.input) > 0 {
			e := h.input[0]
			n := 1
			if latest && e.Kind == 6 {
				for n < len(h.input) && h.input[n].Kind == 6 && h.input[n].PointerID == e.PointerID && h.input[n].PointerType == e.PointerType {
					e = h.input[n]
					n++
				}
			}
			copy(h.input, h.input[n:])
			clear(h.input[len(h.input)-n:])
			h.input = h.input[:len(h.input)-n]
			return e, true
		}
		if h.changed(false) && !h.suspended() {
			return ControlInput{Kind: 3}, true
		}
		return ControlInput{}, false
	}
	if e, ok := next(); ok {
		return e, nil
	}
	if timeout > 0 {
		if err := h.h.Pump(timeout); err != nil {
			return ControlInput{}, err
		}
	}
	e, _ := next()
	return e, nil
}
func (h *waylandWindowHost) changed(consume bool) bool { return h.h.Changed(consume) }
func (h *waylandWindowHost) closing() bool             { return h.requestedClose || h.h.Closing() }
func (h *waylandWindowHost) suspended() bool           { m, ok := h.h.Metrics(); return ok && m.Suspended }

// Wayland does not have an OS modal size/move message loop. The normal event
// owner handles configure immediately after dispatching protocol callbacks.
func (h *waylandWindowHost) setLive(uintptr) {}
func (h *waylandWindowHost) arm(bool)        {}
func (h *waylandWindowHost) expose() bool {
	return uint64(threadid.Current()) == h.owner && h.h.Expose()
}
func (h *waylandWindowHost) wake() bool                            { return h.h.Wake() }
func (h *waylandWindowHost) setCursor(c Cursor) bool               { return c == CursorDefault }
func (h *waylandWindowHost) clipboard(scene.ClipboardRequest) bool { return false }
func (h *waylandWindowHost) dropZones(z []scene.DropZone) bool     { return len(z) == 0 }
func (h *waylandWindowHost) dropAck(uint64, bool) bool             { return false }
func (h *waylandWindowHost) imeFocus(f scene.IMEFocus) bool        { return f.Generation == 0 }
func (h *waylandWindowHost) imeReady()                             {}
func (h *waylandWindowHost) inject(e ControlInput) bool {
	if uint64(threadid.Current()) != h.owner || h.closing() {
		return false
	}
	if e.Kind == 1 {
		h.requestedClose = true
		return true
	}
	if len(h.input) >= 65536 {
		return false
	}
	h.input = append(h.input, e)
	return true
}
func (h *waylandWindowHost) close() { h.h.Close(); h.input = nil }

type waylandCPUSurface struct {
	host   *waylandWindowHost
	copied int
}

func (p *waylandCPUSurface) name() string { return "wayland-shm" }
func (p *waylandCPUSurface) size() (int, int, bool) {
	if p.host == nil {
		return 0, 0, false
	}
	m, ok := p.host.metrics()
	return m.PixelWidth, m.PixelHeight, ok
}
func (p *waylandCPUSurface) submit(s *ownraster.Surface, dirty []image.Rectangle) error {
	p.copied = 0
	if p.host == nil {
		return fmt.Errorf("Wayland presenter closed")
	}
	n, ok, err := p.host.h.Submit(s.Pixels, s.W, s.H, dirty)
	if err != nil {
		return err
	}
	if !ok {
		return errCPUDeferred
	}
	p.copied = n
	return nil
}
func (p *waylandCPUSurface) transferredPixels() int { return p.copied }
func (p *waylandCPUSurface) read(s *ownraster.Surface) error {
	if p.host == nil {
		return fmt.Errorf("Wayland presenter closed")
	}
	return p.host.h.Read(s.Pixels, s.W, s.H)
}
func (p *waylandCPUSurface) close() { p.host = nil }
