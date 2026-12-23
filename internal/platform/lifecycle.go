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
// SDL3's window watch records expose, resize and device changes during pumping.
func PumpLifecycle() (bool, error) {
	n := C.pump_lifecycle()
	if n < 0 {
		return false, sdlError("lifecycle pump")
	}
	return n != 0, nil
}

// QueueQuit enqueues native quit for owner-thread lifecycle fixtures.
func QueueQuit() bool { return C.queue_quit() == 1 }

// QueueExpose requests a redraw through the native window watch.
func QueueExpose(w *Window) bool { return w.injectChange(false) }

// QueueKey enqueues a native key without consuming earlier pending input.
func QueueKey(w *Window, key int) bool { return C.push_key(w.w, C.int(key)) == 1 }

// QueueFixtureText leaves a fixed text event in SDL for ordered delivery tests.
// Its static storage outlives the SDL3 event even on early shutdown.
func QueueFixtureText(w *Window) bool { return C.queue_fixture_text(w.w) == 1 }

// ResizeFixture requests a real native drawable resize on the owning thread.
func ResizeFixture(w *Window, width, height int) {
	C.SDL_SetWindowSize(w.w, C.int(width), C.int(height))
}
