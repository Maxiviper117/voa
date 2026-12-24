//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
static int post_frame_wake(uint32_t kind) {
    SDL_Event e;
    memset(&e, 0, sizeof(e));
    e.type = kind;
    return SDL_PushEvent(&e);
}
*/
import "C"

import "sync/atomic"

// FrameWake is a coalesced thread-safe advisory notification for an SDL owner.
// It contains no window handle. Register it on the SDL owner thread; all
// producers must stop before SDL is torn down.
type FrameWake struct {
	kind   C.uint32_t
	queued atomic.Bool
}

// NewFrameWake registers one private SDL event type. On registration failure,
// the poll methods still work; the caller's bounded idle timeout is the fallback.
func (w *Window) NewFrameWake() *FrameWake {
	if w.frameWake != nil {
		return w.frameWake
	}
	kind := C.SDL_RegisterEvents(1)
	if uint32(kind) == ^uint32(0) {
		kind = 0
	}
	w.frameWake = &FrameWake{kind: kind}
	return w.frameWake
}

// Notify posts at most one outstanding wake. SDL_PushEvent is thread-safe.
// A failed or filtered post must not leave the coalescing flag wedged.
func (f *FrameWake) Notify() {
	if f.kind != 0 && f.queued.CompareAndSwap(false, true) {
		if C.post_frame_wake(f.kind) != 1 {
			f.queued.Store(false)
		}
	}
}
