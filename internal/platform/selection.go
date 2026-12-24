//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
#ifdef VOA_SDL3_GPU
enum {hasGPU=1};
typedef struct {SDL_WindowID id; SDL_AtomicInt redraw, lost;} WindowWatch;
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
        if (e->window.windowID == s->id) SDL_SetAtomicInt(&s->redraw, 1);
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
    if (SDL_AddEventWatch(window_change,s)) return s;
    SDL_free(s);
    return NULL;
}
static void unwatch(WindowWatch *s) {
    if (s) { SDL_RemoveEventWatch(window_change,s); SDL_free(s); }
}
static int changes(WindowWatch *s,int consume) {
    if (consume) SDL_PumpEvents();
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
typedef struct {uint32_t id;WindowFlag redraw,close;} WindowWatch;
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
    SDL_AddEventWatch(window_change,s);
    return s;
}
static void unwatch(WindowWatch *s){
    if(s){SDL_DelEventWatch(window_change,s);free(s);}
}
static int changes(WindowWatch *s,int consume){
    if(consume){SDL_PumpEvents();return SDL_AtomicSet(&s->redraw,0);}
    return SDL_AtomicGet(&s->redraw);
}
static int closing(WindowWatch *s){return SDL_AtomicGet(&s->close);}
static const char *adapter(SDL_Renderer *r){return "";}
#endif
*/
import "C"

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Renderer selects a startup policy for a retained atlas.
type Renderer uint8

const (
	// Auto tries native GPU rendering before software.
	Auto Renderer = iota
	// CPU requires adaptive Blend2D rendering.
	CPU
	// GPU requires an SDL3 hardware device.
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
}

// Used by native lifecycle tests to drive the same SDL watch as OS events.
func (w *Window) injectChange(loss bool) bool {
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
	if policy == CPU && !hasBlend {
		return nil, nil, errors.New("CPU requires the sdl3gpu,blend2d build tags")
	}
	if policy > GPU {
		return nil, nil, fmt.Errorf("invalid renderer %d", policy)
	}
	open := func(accel bool) (*Window, *AtlasRenderer, error) {
		w, err := OpenBackend(title, width, height, accel)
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
		} else if err == nil && (policy == CPU || hasBlend) {
			err = a.UseTiledBlend2D(1, false)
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
		C.unwatch(w.state.watch)
		w.state = nil
	}
}

func (w *Window) closeRequested() bool { return w.state != nil && C.closing(w.state.watch) != 0 }

// NeedsRedraw reports pending drawable damage without consuming queued input.
func (w *Window) NeedsRedraw() bool {
	return w.state != nil && (!w.state.valid || w.metricsDirty || C.changes(w.state.watch, 0) != 0)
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
	s.failed = nil
	defer func() {
		if err != nil {
			s.failed = err
		}
	}()
	if lost && w.accelerated && s.policy == GPU {
		return errors.New("GPU device lost; explicit GPU selection prevents software fallback")
	}
	a.Close()
	*a = AtlasRenderer{w: w}
	C.SDL_DestroyTexture(w.t)
	w.t = nil
	if lost {
		C.SDL_DestroyRenderer(w.r)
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
	w.surface = C.cairo_image_surface_create(0, C.int(width), C.int(height))
	w.c = C.cairo_create(w.surface)
	w.t = C.SDL_CreateTexture(w.r, pixelFormat, 1, C.int(width), C.int(height))
	if w.t == nil {
		return sdlError("replacement texture")
	}
	next, err := NewAtlasRenderer(w)
	if err != nil {
		return err
	}
	*a = *next
	if !w.accelerated && hasBlend {
		if err = a.UseTiledBlend2D(1, false); err != nil {
			return err
		}
	}
	if s.root != nil {
		_, err = a.prepareMotionScene(s.root)
	}
	return err
}

func (a *AtlasRenderer) checkDrawable() error {
	w := a.w
	s := w.state
	if s.failed != nil {
		return s.failed
	}
	change := C.changes(s.watch, 1)
	if change == 2 {
		return a.rebuild(true, w.Width, w.Height)
	}
	if change != 0 || w.metricsDirty {
		s.valid = false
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
	return a.w.state != nil && a.w.state.policy == Auto && a.w.accelerated && errors.As(err, &native)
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
	if err == nil {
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
