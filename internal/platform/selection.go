//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
extern void voaLiveFrame(uintptr_t handle);
#ifdef VOA_SDL3_GPU
enum {hasGPU=1};
typedef struct {SDL_WindowID id; SDL_AtomicInt redraw, lost; uint64_t owner; uintptr_t live; int armed, running;} WindowWatch;
static void live_expose(WindowWatch *s) {
    // The SDL watch can run on posting threads: only the owner can read
    // or invoke the live handle or change its non-atomic guard.
    if (SDL_GetCurrentThreadID()!=s->owner || !s->armed || !s->live || s->running) return;
    s->running=1; voaLiveFrame(s->live); s->running=0;
}
static bool SDLCALL window_change(void *data, SDL_Event *e) {
    WindowWatch *s = data;
    switch (e->type) {
    case SDL_EVENT_WINDOW_EXPOSED:
    case SDL_EVENT_WINDOW_RESTORED:
    case SDL_EVENT_WINDOW_SHOWN:
    case SDL_EVENT_WINDOW_RESIZED:
    case SDL_EVENT_WINDOW_PIXEL_SIZE_CHANGED:
    case SDL_EVENT_WINDOW_DISPLAY_CHANGED:
    case SDL_EVENT_WINDOW_DISPLAY_SCALE_CHANGED:
        if (e->window.windowID == s->id) {
            SDL_SetAtomicInt(&s->redraw, 1);
            if (e->type==SDL_EVENT_WINDOW_EXPOSED) live_expose(s);
        }
        break;
    case SDL_EVENT_RENDER_DEVICE_LOST:
    case SDL_EVENT_RENDER_DEVICE_RESET:
    case SDL_EVENT_RENDER_TARGETS_RESET:
        if (!e->render.windowID || e->render.windowID == s->id) SDL_SetAtomicInt(&s->lost, 1);
        break;
    }
    return true;
}
static bool inject_change(SDL_Window *w,int lost) {
    SDL_Event e;
    SDL_zero(e);
    if (lost) {
        e.type = SDL_EVENT_RENDER_DEVICE_LOST;
        e.render.windowID = SDL_GetWindowID(w);
    } else {
        e.type = SDL_EVENT_WINDOW_EXPOSED;
        e.window.windowID = SDL_GetWindowID(w);
    }
    return SDL_PushEvent(&e);
}
static WindowWatch *watch_window(SDL_Window *w) {
    WindowWatch *s = SDL_calloc(1,sizeof(*s));
    if (!s) return NULL;
    s->id = SDL_GetWindowID(w);
    s->owner=SDL_GetCurrentThreadID();
    if (SDL_AddEventWatch(window_change,s)) return s;
    SDL_free(s);
    return NULL;
}
static void unwatch(WindowWatch *s) {
    if (s) { SDL_RemoveEventWatch(window_change,s); SDL_free(s); }
}
static int changes(WindowWatch *s,int consume) {
    if (consume==1) SDL_PumpEvents();
    int redraw = consume ? SDL_SetAtomicInt(&s->redraw,0) : SDL_GetAtomicInt(&s->redraw);
    int lost = consume ? SDL_SetAtomicInt(&s->lost,0) : SDL_GetAtomicInt(&s->lost);
    return lost ? 2 : redraw;
}
static int closing(WindowWatch *s){return 0;}
static const char *adapter(SDL_Renderer *r) {
    SDL_GPUDevice *d = SDL_GetGPURendererDevice(r);
    return SDL_GetStringProperty(SDL_GetGPUDeviceProperties(d),SDL_PROP_GPU_DEVICE_NAME_STRING,"");
}
#else
enum {hasGPU=0};
// SDL2's public SDL_atomic_t is one int. Watch callbacks may run on
// a posting thread, so only touch C-owned atomic flags here.
typedef struct {int value;} WindowFlag;
int SDL_AtomicGet(WindowFlag*);
int SDL_AtomicSet(WindowFlag*,int);
typedef int (*WindowFilter)(void*,SDL_Event*);
void SDL_AddEventWatch(WindowFilter,void*);
void SDL_DelEventWatch(WindowFilter,void*);
typedef struct {uint32_t id;WindowFlag redraw,close; uint64_t owner; uintptr_t live; int armed,running;} WindowWatch;
unsigned long SDL_ThreadID(void);
static void live_expose(WindowWatch *s){
    if ((uint64_t)SDL_ThreadID()!=s->owner || !s->armed || !s->live || s->running) return;
    s->running=1; voaLiveFrame(s->live); s->running=0;
}
enum {WindowEvent=0x200,Shown=1,Exposed=3,Moved=4,Resized=5,SizeChanged=6,Restored=9,CloseRequested=14,DisplayChanged=18};
static int window_change(void *data, SDL_Event *e){
    if(e->type!=WindowEvent)return 1;
    WindowWatch *s=data;
    uint32_t id;
    memcpy(&id,e->padding+8,sizeof(id));
    if(id!=s->id)return 1;
    switch(e->padding[12]){
    case Shown: case Exposed: case Moved: case Resized: case SizeChanged: case Restored: case DisplayChanged:
        SDL_AtomicSet(&s->redraw,1);
        if(e->padding[12]==Exposed)live_expose(s);
        break;
    case CloseRequested:
        SDL_AtomicSet(&s->close,1);
        break;
    }
    return 1;
}
static bool inject_change(SDL_Window *w,int lost){
    if(lost)return false;
    SDL_Event e={0};
    uint32_t id=SDL_GetWindowID(w);
    e.type=WindowEvent;
    memcpy(e.padding+8,&id,sizeof(id));
    e.padding[12]=Exposed;
    return SDL_PushEvent(&e)==1;
}
static WindowWatch *watch_window(SDL_Window *w){
    WindowWatch *s=calloc(1,sizeof(*s));
    if(!s)return NULL;
    s->id=SDL_GetWindowID(w);
    s->owner=(uint64_t)SDL_ThreadID();
    SDL_AddEventWatch(window_change,s);
    return s;
}
static void unwatch(WindowWatch *s){
    if(s){SDL_DelEventWatch(window_change,s);free(s);}
}
static int changes(WindowWatch *s,int consume){
    if(consume){if(consume==1)SDL_PumpEvents();return SDL_AtomicSet(&s->redraw,0);}
    return SDL_AtomicGet(&s->redraw);
}
static int closing(WindowWatch *s){return SDL_AtomicGet(&s->close);}
static const char *adapter(SDL_Renderer *r){return "";}
#endif
static void set_live(WindowWatch *s,uintptr_t handle){s->live=handle;}
static void arm_live(WindowWatch *s,int armed){s->armed=armed;}
*/
import "C"

import (
	"errors"
	"fmt"
	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"os"
	"runtime/cgo"
	"slices"
	"strings"
	"unsafe"
)

// Renderer selects a startup policy for a retained atlas.
type Renderer uint8

const (
	// Auto tries native GPU rendering before software.
	Auto Renderer = iota
	// CPU uses the retained native Voa rasterizer.
	CPU
	// GPU requires a qualified hardware device on the selected backend.
	GPU
)

type presentation struct {
	policy Renderer
	watch  *C.WindowWatch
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
	var lost C.int
	if loss {
		lost = 1
	}
	return bool(C.inject_change(w.w, lost))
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
	if mode == "" && vulkan.Compiled() {
		mode = "auto"
	}
	if mode != "" && mode != "auto" && mode != "native" && mode != "sdl" {
		return nil, nil, fmt.Errorf("invalid VOA_WINDOW_HOST %q", mode)
	}
	if (mode == "native" || mode == "auto") && policy != CPU && vulkan.Compiled() {
		if w, a, e := openVulkanRenderer(title, width, height, policy); e == nil {
			return w, a, nil
		} else if policy == GPU {
			return nil, nil, e
		}
	}
	if mode == "native" {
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
		if policy == Auto && C.hasGPU != 0 {
			if w, a, e := openRenderer(title, width, height, GPU, openNativeCPUSurface); e == nil {
				w.state.policy = Auto
				return w, a, nil
			}
		}
		if w, a, e := openNativeRenderer(title, width, height, policy); e == nil {
			return w, a, nil
		}
		// No native resource survives a failed probe.
		w, a, e := openRenderer(title, width, height, CPU, openNativeCPUSurface)
		if e == nil {
			w.state.policy = policy
		}
		return w, a, e
	}
	return openRenderer(title, width, height, policy, openNativeCPUSurface)
}

func openRenderer(title string, width, height int, policy Renderer, openNative func(unsafe.Pointer) cpuSurface) (*Window, *AtlasRenderer, error) {
	if policy > GPU {
		return nil, nil, fmt.Errorf("invalid renderer %d", policy)
	}
	open := func(accel bool) (*Window, *AtlasRenderer, error) {
		w, err := openBackend(title, width, height, accel, openNative)
		if err != nil {
			return nil, nil, err
		}
		a, err := NewAtlasRenderer(w)
		if err == nil && accel {
			_, driver := w.Backend()
			name := C.GoString(C.adapter(w.r))
			if !hardware(driver, name) {
				err = fmt.Errorf("unsupported GPU %q (%s)", name, driver)
			} else {
				err = a.gpu.open(w)
			}
		} else if err == nil {
			err = a.UseOwnCPU()
		}
		if err == nil {
			w.state = &presentation{policy: policy, watch: C.watch_window(w.w)}
			if w.state.watch == nil {
				err = sdlError("window event watch")
			}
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
	if policy != CPU && C.hasGPU != 0 {
		w, a, err := open(true)
		if err == nil {
			return w, a, nil
		}
		if policy == GPU {
			return nil, nil, fmt.Errorf("GPU unavailable: %w", err)
		}
	} else if policy == GPU {
		return nil, nil, errors.New("GPU requires the sdl3gpu build tag")
	}
	return open(false)
}

func (w *Window) stopWatch() {
	if w.state != nil {
		w.clearLiveFrame()
		if w.host == nil {
			C.unwatch(w.state.watch)
		}
		w.state = nil
	}
}

func (w *Window) closeRequested() bool {
	if w.host != nil {
		return w.host.closing()
	}
	return w.state != nil && C.closing(w.state.watch) != 0
}

// NeedsRedraw reports pending drawable damage without consuming queued input.
func (w *Window) NeedsRedraw() bool {
	if w.host != nil {
		return w.state != nil && !w.host.suspended() && (!w.state.valid || w.metricsDirty || w.host.changed(false))
	}
	return w.state != nil && (!w.state.valid || w.metricsDirty || C.changes(w.state.watch, 0) != 0)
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
		C.set_live(w.state.watch, C.uintptr_t(handle))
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
			C.arm_live(w.state.watch, 0)
			C.set_live(w.state.watch, 0)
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
	C.arm_live(w.state.watch, 1)
	return func() { C.arm_live(w.state.watch, 0) }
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
	if w.t != nil {
		C.SDL_DestroyTexture(w.t)
	}
	w.t = nil
	if lost {
		if w.r != nil {
			C.SDL_DestroyRenderer(w.r)
		}
		w.accelerated = false
		w.r = C.voa_renderer(w.w, 0)
		if w.r == nil {
			return sdlError("software recovery")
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
		w.t = C.SDL_CreateTexture(w.r, pixelFormat, 1, C.int(width), C.int(height))
		if w.t == nil {
			return sdlError("replacement texture")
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
			if e := a.own.resize(width, height); e != nil {
				return e
			}
		} else if e := a.gpu.resize(w, width, height); e != nil {
			return e
		}
		if w.cpuPresent == nil {
			texture := C.SDL_CreateTexture(w.r, pixelFormat, 1, C.int(width), C.int(height))
			if texture == nil {
				return sdlError("resize presentation texture")
			}
			C.SDL_DestroyTexture(w.t)
			w.t = texture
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
	consume := C.int(1)
	if s.live != 0 {
		consume = 2
	}
	var change C.int
	if w.host != nil {
		if w.host.changed(true) {
			change = 1
		}
	} else {
		change = C.changes(s.watch, consume)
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
