//go:build !android && !nativeonly && (legacysdl || sdl3gpu) && (linux || (windows && amd64))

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
	"unsafe"
)

const legacySDL = true

func legacyGPUAvailable() bool { return C.hasGPU != 0 }

type legacyPresentation struct{ watch *C.WindowWatch }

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
			w.state = &presentation{policy: policy, legacyPresentation: legacyPresentation{watch: C.watch_window(w.w)}}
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

func (w *Window) injectLegacyChange(loss bool) bool {
	var lost C.int
	if loss {
		lost = 1
	}
	return bool(C.inject_change(w.w, lost))
}
func (w *Window) stopLegacyWatch()              { C.unwatch(w.state.watch) }
func (w *Window) legacyClosing() bool           { return C.closing(w.state.watch) != 0 }
func (w *Window) legacyChanges(consume int) int { return int(C.changes(w.state.watch, C.int(consume))) }
func (w *Window) setLegacyLive(handle uintptr)  { C.set_live(w.state.watch, C.uintptr_t(handle)) }
func (w *Window) armLegacyLive(armed bool) {
	v := 0
	if armed {
		v = 1
	}
	C.arm_live(w.state.watch, C.int(v))
}
func (w *Window) rebuildLegacyTarget(lost bool) error {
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
	return nil
}
func (w *Window) createLegacyTexture(width, height int) error {
	if w.cpuPresent == nil {
		w.t = C.SDL_CreateTexture(w.r, pixelFormat, 1, C.int(width), C.int(height))
		if w.t == nil {
			return sdlError("replacement texture")
		}
	}
	return nil
}
func (w *Window) resizeLegacyTexture(width, height int) error {
	if w.cpuPresent == nil {
		texture := C.SDL_CreateTexture(w.r, pixelFormat, 1, C.int(width), C.int(height))
		if texture == nil {
			return sdlError("resize presentation texture")
		}
		C.SDL_DestroyTexture(w.t)
		w.t = texture
	}
	return nil
}

func openLegacyRenderer(title string, width, height int, policy Renderer) (*Window, *AtlasRenderer, error) {
	return openRenderer(title, width, height, policy, openNativeCPUSurface)
}
