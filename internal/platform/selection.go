//go:build !android && (linux || (windows && amd64))

package platform

/*
#include "native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"os"
	"runtime"
	"runtime/cgo"
	"slices"
	"strings"
)

// Renderer is the shared startup policy.
type Renderer = nativehost.Renderer

const (
	// Auto qualifies native GPU or CPU.
	Auto = nativehost.Auto
	// CPU selects retained native software.
	CPU = nativehost.CPU
	// GPU requires a qualified hardware device.
	GPU = nativehost.GPU
)

type presentation struct {
	policy Renderer
	legacyPresentation
	root   *Node
	valid  bool
	poses  []LayerPose
	static bool
	failed error
	live   cgo.Handle
}

// Used by native lifecycle tests to drive the same SDL watch as OS events.
func (w *Window) injectChange(loss bool) bool {
	if w.host != nil {
		return !loss && w.host.expose()
	}
	return w.injectLegacyChange(loss)
}

func hardware(driver, name string) bool {
	if driver != "direct3d12" && driver != "vulkan" {
		return false
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return false
	}
	for _, s := range []string{"llvmpipe", "lavapipe", "swiftshader", "software", "basic render", "warp", "softpipe", "cpu renderer", "virtualbox", "virgl", "vmware"} {
		if strings.Contains(name, s) {
			return false
		}
	}
	// SDL exposes adapter names rather than a portable device-type enum.
	// Fail closed on unfamiliar drivers, but accept integrated adapters.
	for _, family := range []string{"nvidia", "geforce", "intel", "amd", "radeon", "apple", "adreno", "mali", "arc graphics"} {
		if strings.Contains(name, family) {
			return true
		}
	}
	return false
}

// OpenRenderer creates a paired window and atlas on the calling OS thread.
func OpenRenderer(title string, width, height int, policy Renderer) (*Window, *AtlasRenderer, error) {
	if policy > GPU {
		return nil, nil, fmt.Errorf("invalid renderer %d", policy)
	}
	presentMode := os.Getenv("VOA_CPU_PRESENT")
	if presentMode != "" && presentMode != "sdl" && presentMode != "auto" && presentMode != "native" {
		return nil, nil, fmt.Errorf("invalid VOA_CPU_PRESENT %q", presentMode)
	}
	mode := os.Getenv("VOA_WINDOW_HOST")
	if mode == "wayland" {
		if presentMode == "sdl" {
			return nil, nil, fmt.Errorf("Wayland requires native presentation")
		}
		return openWaylandRenderer(title, width, height, policy)
	}
	forceX11 := mode == "x11"
	if forceX11 {
		if runtime.GOOS != "linux" {
			return nil, nil, fmt.Errorf("X11 is a Linux-only window host")
		}
		mode = "native"
	}
	if mode == "" && !legacySDL {
		mode = "native"
	}
	if !legacySDL && (mode == "sdl" || presentMode == "sdl") {
		return nil, nil, fmt.Errorf("SDL backend not included in native-only build")
	}
	if mode == "" && vulkan.Compiled() {
		mode = "auto"
	}
	if mode != "" && mode != "auto" && mode != "native" && mode != "sdl" {
		return nil, nil, fmt.Errorf("invalid VOA_WINDOW_HOST %q", mode)
	}
	if mode == "native" && presentMode == "sdl" {
		return nil, nil, fmt.Errorf("native window host requires native CPU presentation")
	}
	if !forceX11 && preferWayland(mode, presentMode, waylandCompiled(), os.Getenv("WAYLAND_DISPLAY"), os.Getenv("WAYLAND_SOCKET"), os.Getenv("XDG_SESSION_TYPE")) {
		w, a, err := openWaylandRenderer(title, width, height, policy)
		if err == nil {
			return w, a, nil
		}
		if !waylandFallback(mode, legacySDL, policy, os.Getenv("DISPLAY")) {
			return nil, nil, fmt.Errorf("native Wayland startup: %w", err)
		}
		// A failed native Wayland owner is fully disposed. Only a detected
		// X11 display (or explicit legacy Auto) permits another host probe.
		w, a, fallback := openRendererMode(title, width, height, policy, mode, presentMode)
		if fallback != nil {
			return nil, nil, errors.Join(fmt.Errorf("native Wayland startup: %w", err), fallback)
		}
		return w, a, nil
	}
	return openRendererMode(title, width, height, policy, mode, presentMode)
}

func preferWayland(mode, present string, compiled bool, display, socket, session string) bool {
	if !compiled || present == "sdl" || (mode != "native" && mode != "auto") {
		return false
	}
	return display != "" || socket != "" || strings.EqualFold(strings.TrimSpace(session), "wayland")
}

func waylandFallback(mode string, legacy bool, policy Renderer, xDisplay string) bool {
	return (mode == "native" || mode == "auto") && (xDisplay != "" || mode == "auto" && legacy && policy != GPU)
}

func openRendererMode(title string, width, height int, policy Renderer, mode, presentMode string) (*Window, *AtlasRenderer, error) {
	if (mode == "native" || mode == "auto") && policy != CPU && vulkan.Compiled() {
		if w, a, e := openVulkanRenderer(title, width, height, policy); e == nil {
			return w, a, nil
		} else if policy == GPU {
			return nil, nil, e
		}
	}
	if mode == "native" || (mode == "auto" && !legacySDL) {
		if policy == GPU {
			return nil, nil, fmt.Errorf("native GPU requires the nativevulkan build tag")
		}
		if presentMode == "sdl" {
			return nil, nil, fmt.Errorf("native window host requires native CPU presentation")
		}
		return openNativeRenderer(title, width, height, policy)
	}
	if mode == "auto" && policy != GPU && presentMode != "sdl" {
		// Auto renderer still prefers qualified GPU hardware. Only its CPU
		// fallback can switch host. Explicit CPU probes native first.
		if policy == Auto && legacyGPUAvailable() {
			if w, a, e := openLegacyRenderer(title, width, height, GPU); e == nil {
				w.state.policy = Auto
				return w, a, nil
			}
		}
		if w, a, e := openNativeRenderer(title, width, height, policy); e == nil {
			return w, a, nil
		}
		// No native resource survives a failed probe.
		w, a, e := openLegacyRenderer(title, width, height, CPU)
		if e == nil {
			w.state.policy = policy
		}
		return w, a, e
	}
	return openLegacyRenderer(title, width, height, policy)
}

func (w *Window) stopWatch() {
	if w.state != nil {
		w.clearLiveFrame()
		if w.host == nil {
			w.stopLegacyWatch()
		}
		w.state = nil
	}
}

func (w *Window) closeRequested() bool {
	if w.host != nil {
		return w.host.closing()
	}
	return w.state != nil && w.legacyClosing()
}

// NeedsRedraw reports pending drawable damage without consuming queued input.
func (w *Window) NeedsRedraw() bool {
	if w.host != nil {
		return w.state != nil && !w.host.suspended() && (!w.state.valid || w.metricsDirty || w.host.changed(false))
	}
	return w.state != nil && (!w.state.valid || w.metricsDirty || w.legacyChanges(0) != 0)
}

// SetLiveFrame registers a render-only callback on the window owner. It is
// invoked only from an armed native pump during native exposure. It must not poll
// events, close the window or block on application state.
func (w *Window) SetLiveFrame(fn func()) func() {
	if w.state == nil || fn == nil {
		return func() {}
	}
	w.clearLiveFrame()
	handle := cgo.NewHandle(fn)
	w.state.live = handle
	if w.host != nil {
		w.host.setLive(uintptr(handle))
	} else {
		w.setLegacyLive(uintptr(handle))
	}
	return func() {
		if w.state != nil && w.state.live == handle {
			w.clearLiveFrame()
		}
	}
}

func (w *Window) clearLiveFrame() {
	if w.state != nil && w.state.live != 0 {
		if w.host != nil {
			w.host.arm(false)
			w.host.setLive(0)
		} else {
			w.armLegacyLive(false)
			w.setLegacyLive(0)
		}
		w.state.live.Delete()
		w.state.live = 0
	}
}

func (w *Window) armLivePump() func() {
	if w.state == nil || w.state.live == 0 {
		return func() {}
	}
	if w.host != nil {
		w.host.arm(true)
		return func() { w.host.arm(false) }
	}
	w.armLegacyLive(true)
	return func() { w.armLegacyLive(false) }
}

// LiveExposeFixture injects an expose while the native pump is armed. The
// callback must finish before this returns, just as during a modal resize.
func LiveExposeFixture(w *Window) bool {
	defer w.armLivePump()()
	return w.injectChange(false)
}

// Replace only renderer-owned resources. Preserve the native window, input
// queue, scene node identities, motion tracks and application state.
func (a *AtlasRenderer) rebuild(lost bool, width, height int) error {
	w := a.w
	m := w.Metrics()
	if next, ok := w.queryMetrics(); ok {
		m = next
	} else if width != w.Width || height != w.Height {
		m = NewDisplayMetrics(width, height, width, height, m.Scale)
	}
	return a.rebuildMetrics(lost, m)
}

func (a *AtlasRenderer) rebuildMetrics(lost bool, m DisplayMetrics) (err error) {
	w := a.w
	s := w.state
	s.valid = false
	if w.vulkan != nil {
		err = a.rebuildVulkan(lost, m)
		w.state.failed = err
		return err
	}
	if w.cpuPresent != nil {
		if lost && w.nativeCPUFallback {
			w.cpuPresent.target.close()
			w.cpuPresent = nil
			w.nativeCPUFallback = false
		} else {
			w.cpuPresent.invalidate()
			lost = false
		}
	}
	s.failed = nil
	defer func() {
		if err != nil {
			s.failed = err
		}
	}()
	if !lost && m.Scale == w.Metrics().Scale && (a.own != nil || a.gpu.enabled(w)) {
		return a.resizeSameScale(m)
	}
	if lost && w.accelerated && s.policy == GPU {
		return errors.New("GPU device lost; explicit GPU selection prevents software fallback")
	}
	a.Close()
	*a = AtlasRenderer{w: w}
	if w.host == nil {
		if err = w.rebuildLegacyTarget(lost); err != nil {
			return err
		}
	}
	if lost {
		if next, ok := w.queryMetrics(); ok {
			m = next
		}
	}
	w.setMetrics(m)
	width, height := w.Width, w.Height
	C.cairo_destroy(w.c)
	C.cairo_surface_destroy(w.surface)
	cw, ch := width, height
	if w.cpuPresent != nil {
		cw, ch = 1, 1
	}
	w.surface = C.cairo_image_surface_create(0, C.int(cw), C.int(ch))
	w.c = C.cairo_create(w.surface)
	if w.cpuPresent == nil {
		if err = w.createLegacyTexture(width, height); err != nil {
			return err
		}
	}
	next, err := NewAtlasRenderer(w)
	if err != nil {
		return err
	}
	*a = *next
	if !w.accelerated {
		if err = a.UseOwnCPU(); err != nil {
			return err
		}
	} else {
		if err = a.gpu.open(w); err != nil {
			return err
		}
	}
	if s.root != nil {
		_, err = a.prepareMotionScene(s.root)
	}
	return err
}

// A same-DPI resize only replaces resolution-dependent drawables. The
// immutable glyph masks, shaped runs, fonts, atlas and pipeline stay live.
func (a *AtlasRenderer) resizeSameScale(m DisplayMetrics) error {
	w := a.w
	width, height := m.PixelWidth, m.PixelHeight
	if width != w.Width || height != w.Height {
		if a.own != nil {
			if e := a.own.Resize(width, height); e != nil {
				return e
			}
		} else if e := a.gpu.resize(w, width, height); e != nil {
			return e
		}
		if w.cpuPresent == nil {
			if err := w.resizeLegacyTexture(width, height); err != nil {
				return err
			}
		}
		if w.cpuPresent == nil {
			C.cairo_destroy(w.c)
			C.cairo_surface_destroy(w.surface)
			w.surface = C.cairo_image_surface_create(0, C.int(width), C.int(height))
			w.c = C.cairo_create(w.surface)
		}
	}
	w.setMetrics(m)
	a.ready = false
	a.gpu.invalidate()
	if w.state.root != nil {
		_, e := a.prepareMotionScene(w.state.root)
		return e
	}
	return nil
}

func (a *AtlasRenderer) checkDrawable() error {
	w := a.w
	s := w.state
	if s.failed != nil {
		return s.failed
	}
	// The application owns all pumping while a live callback is registered.
	// A reentrant render must never call SDL_PumpEvents inside an expose callback.
	consume := 1
	if s.live != 0 {
		consume = 2
	}
	var change int
	if w.host != nil {
		if w.host.changed(true) {
			change = 1
		}
	} else {
		change = w.legacyChanges(consume)
	}
	if change == 2 && w.cpuPresent == nil {
		return a.rebuild(true, w.Width, w.Height)
	}
	if change != 0 || w.metricsDirty {
		s.valid = false
		if w.cpuPresent != nil {
			w.cpuPresent.invalidate()
		}
		// Minimized or transient zero/invalid outputs keep the last valid
		// drawable. A future native event or periodic query retries.
		if m, ok := w.queryMetrics(); ok {
			w.metricsDirty = false
			if m != w.Metrics() {
				return a.rebuildMetrics(false, m)
			}
		}
	}
	return nil
}

// SyncDrawable reconciles pending native DPI/size changes before mapping scene
// geometry. Only the render thread may call it.
func (a *AtlasRenderer) SyncDrawable() error {
	if a.w.state == nil {
		return nil
	}
	return a.checkDrawable()
}

type renderError struct{ error }

func (a *AtlasRenderer) recoverable(err error) bool {
	var native renderError
	return a.w.state != nil && ((a.w.state.policy == Auto && a.w.accelerated) || a.w.nativeCPUFallback) && errors.As(err, &native)
}

// MotionFrame presents a prepared scene. A skipped frame issues no draw
// commands. Every actual presentation reconstructs the entire backbuffer.
func (a *AtlasRenderer) MotionFrame(poses []LayerPose, shot string) (AtlasStats, error) {
	s := a.w.state
	if s == nil {
		return a.motionFrame(poses, shot)
	}
	err := a.checkDrawable()
	if err == nil && s.valid && !s.static && shot == "" && slices.Equal(poses, s.poses) {
		return AtlasStats{}, nil
	}
	s.valid = false
	var st AtlasStats
	if err == nil {
		st, err = a.motionFrame(poses, shot)
	}
	if a.recoverable(err) {
		if e := a.rebuild(true, a.w.Width, a.w.Height); e != nil {
			return st, errors.Join(err, e)
		}
		st, err = a.motionFrame(poses, shot)
	}
	if err == nil && !st.Deferred {
		s.valid = true
		s.static = false
		s.poses = append(s.poses[:0], poses...)
	}
	return st, err
}

// PrepareMotionScene replaces the retained geometry and invalidates presentation.
func (a *AtlasRenderer) PrepareMotionScene(root *Node) (AtlasStats, error) {
	s := a.w.state
	if s != nil {
		if err := a.checkDrawable(); err != nil {
			if !a.recoverable(err) {
				return AtlasStats{}, err
			}
			if e := a.rebuild(true, a.w.Width, a.w.Height); e != nil {
				return AtlasStats{}, errors.Join(err, e)
			}
		}
		s.valid = false
		s.root = root
	}
	st, err := a.prepareMotionScene(root)
	if a.recoverable(err) {
		err = a.rebuild(true, a.w.Width, a.w.Height)
		st = a.stats
	}
	return st, err
}
