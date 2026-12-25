//go:build linux && nativewayland

package platform

import (
	"fmt"
	"image"
	"runtime"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"github.com/Maxiviper117/voa/internal/platform/wayland"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/internal/threadid"
)

// Native Wayland owns XDG shell, framebuffer transport, and seat input.
type waylandWindowHost struct {
	h              *wayland.Host
	owner          uint64
	requestedClose bool
}

func openWaylandRenderer(title string, w, h int, policy Renderer) (*Window, *AtlasRenderer, error) {
	if policy != CPU && vulkan.Compiled() {
		runtime.LockOSThread()
		native, err := wayland.Open(title, w, h)
		if err != nil {
			runtime.UnlockOSThread()
			return nil, nil, err
		}
		host := &waylandWindowHost{h: native, owner: uint64(threadid.Current())}
		d, s, ok := native.GPUHandles()
		if ok {
			win, atlas, e := pairVulkanHost(host, vulkan.Surface{Kind: vulkan.SurfaceWayland, Connection: d, Window: s}, policy)
			if e == nil {
				return win, atlas, nil
			}
			// pairVulkanHost owns teardown and the OS-thread lock on failure.
			if policy == GPU {
				return nil, nil, e
			}
		} else {
			host.close()
			runtime.UnlockOSThread()
			if policy == GPU {
				return nil, nil, fmt.Errorf("Wayland Vulkan surface handles unavailable")
			}
		}
		// Auto probes a fresh CPU host only after the failed GPU owner has
		// been fully disposed.
	}
	if policy == GPU {
		return nil, nil, fmt.Errorf("Wayland GPU requires the nativevulkan build tag")
	}
	runtime.LockOSThread()
	native, err := wayland.Open(title, w, h)
	if err != nil {
		runtime.UnlockOSThread()
		return nil, nil, err
	}
	return pairWayland(native, policy)
}
func pairWayland(h *wayland.Host, policy Renderer) (*Window, *AtlasRenderer, error) {
	host := &waylandWindowHost{h: h, owner: uint64(threadid.Current())}
	return pairNativeHost(host, host.cpuSurface(), policy)
}
func (h *waylandWindowHost) cpuSurface() cpuSurface                 { return &waylandCPUSurface{host: h} }
func (h *waylandWindowHost) gpuPresentHook() (uintptr, uintptr)     { return h.h.GPUPresentHook() }
func (h *waylandWindowHost) prepareGPU(w, height int) (bool, error) { return h.h.PrepareGPU(w, height) }
func (h *waylandWindowHost) name() string                           { return "wayland" }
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
		if e, ok := h.h.NextInput(latest); ok {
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
func (h *waylandWindowHost) wake() bool                              { return h.h.Wake() }
func (h *waylandWindowHost) setCursor(c Cursor) bool                 { return h.h.Cursor(int(c)) }
func (h *waylandWindowHost) clipboard(r scene.ClipboardRequest) bool { return h.h.Clipboard(r) }
func (h *waylandWindowHost) dropZones(z []scene.DropZone) bool       { return h.h.DropZones(z) }
func (h *waylandWindowHost) dropAck(serial uint64, accepted bool) bool {
	return h.h.DropAck(serial, accepted)
}

// Direct XKB handles unconsumed keys; the compositor text-input-v3
// protocol supplies native composition batches when available.
func (h *waylandWindowHost) imeFocus(f scene.IMEFocus) bool { return h.h.IMEFocus(f) }
func (h *waylandWindowHost) imeReady()                      { h.h.IMEReady() }
func (h *waylandWindowHost) inject(e ControlInput) bool {
	if uint64(threadid.Current()) != h.owner || h.closing() {
		return false
	}
	if e.Kind == 1 {
		h.requestedClose = true
		return true
	}
	return h.h.Inject(e)
}
func (h *waylandWindowHost) close() { h.h.Close() }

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
