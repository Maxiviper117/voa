//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
#ifndef VOA_SDL3_GPU

int SDL_PeepEvents(SDL_Event*, int, int, uint32_t, uint32_t);
#endif

// Leave text, keys and pointer input in SDL until the actor can accept them.
static int pump_lifecycle(void){
 SDL_Event e;
 SDL_PumpEvents();
#ifdef VOA_SDL3_GPU
 int n=SDL_PeepEvents(&e,1,SDL_GETEVENT,SDL_EVENT_QUIT,SDL_EVENT_QUIT);
 if(n!=0)return n;
 return SDL_PeepEvents(&e,1,SDL_GETEVENT,SDL_EVENT_WINDOW_CLOSE_REQUESTED,SDL_EVENT_WINDOW_CLOSE_REQUESTED);
#else
 return SDL_PeepEvents(&e,1,2,0x100,0x100);
#endif
}
static int queue_fixture_text(SDL_Window *w){
 return push_text(w,"abc");
}
static int queue_close(SDL_Window *w){
 SDL_Event e;
 memset(&e,0,sizeof e);
#ifdef VOA_SDL3_GPU
 e.type=SDL_EVENT_WINDOW_CLOSE_REQUESTED;
 e.window.windowID=SDL_GetWindowID(w);
#else
 e.type=0x200;
 uint32_t id=SDL_GetWindowID(w);
 memcpy(e.padding+8,&id,sizeof(id));
 e.padding[12]=14;
#endif
 return SDL_PushEvent(&e);
}
static int queue_quit(void){
 SDL_Event e;
 memset(&e,0,sizeof e);
#ifdef VOA_SDL3_GPU
 e.type=SDL_EVENT_QUIT;
#else
 e.type=0x100;
#endif
 return SDL_PushEvent(&e);
}
*/
import "C"

// PumpLifecycle processes OS events without consuming ordered user input.
// Window watches flag exposure and resize. SDL3 also reports device changes.
func PumpLifecycle(w *Window) (bool, error) {
	defer w.armLivePump()()
	if w.host != nil {
		err := w.host.pump()
		if err != nil {
			w.hostErr = err
		}
		return w.host.closing(), err
	}
	n := C.pump_lifecycle()
	if n < 0 {
		return false, sdlError("lifecycle pump")
	}
	return n != 0 || w.closeRequested(), nil
}

// QueueWindowClose posts a close request for one native window.
func QueueWindowClose(w *Window) bool {
	if w.host != nil {
		return w.host.inject(ControlInput{Kind: 1})
	}
	return C.queue_close(w.w) == 1
}

// QueueQuit enqueues native quit for owner-thread lifecycle fixtures.
func QueueQuit() bool { return C.queue_quit() == 1 }

// QueueExpose requests a redraw through the native window watch.
func QueueExpose(w *Window) bool { return w.injectChange(false) }

// QueueKey enqueues a native key without consuming earlier pending input.
func QueueKey(w *Window, key int) bool {
	if w.host != nil {
		return w.host.inject(ControlInput{Kind: 5, Key: key})
	}
	return C.push_key(w.w, C.int(key)) == 1
}

// QueueFixtureText leaves a fixed text event in SDL for ordered delivery tests.
// Its static storage outlives the SDL3 event even on early shutdown.
func QueueFixtureText(w *Window) bool {
	if w.host != nil {
		return w.host.inject(ControlInput{Kind: 4, Text: "abc"})
	}
	return C.queue_fixture_text(w.w) == 1
}

// ResizeFixture requests a real native drawable resize on the owning thread.
func ResizeFixture(w *Window, width, height int) {
	if w.host != nil {
		w.host.resize(width, height)
		return
	}
	C.SDL_SetWindowSize(w.w, C.int(width), C.int(height))
}

// QueueLogicalClickFixture posts a click at a logical UI coordinate using the
// native window's current unit transform. It is left for the normal event pump.
func QueueLogicalClickFixture(w *Window, x, y float64) bool {
	if w.host != nil {
		return w.queueHost(ControlInput{Kind: 2, X: x, Y: y})
	}
	nx, ny := w.Metrics().LogicalToNative(x, y)
	return C.push_click(w.w, C.int(nx), C.int(ny)) == 1
}
