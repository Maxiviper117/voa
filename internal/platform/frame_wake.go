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

import (
	"sync"
	"sync/atomic"
)

// FrameWake is a coalesced thread-safe advisory notification for a window owner.
// Register it on the owner thread. Stop serializes teardown with producers.
type FrameWake struct {
	kind    C.uint32_t
	mu      sync.Mutex
	host    windowHost
	stopped bool
	queued  atomic.Bool
}

// NewFrameWake registers a platform wake. On registration failure,
// the poll methods still work; the caller's bounded idle timeout is the fallback.
func (w *Window) NewFrameWake() *FrameWake {
	if w.frameWake != nil {
		return w.frameWake
	}
	if w.host != nil {
		w.frameWake = &FrameWake{kind: 1, host: w.host}
		return w.frameWake
	}
	kind := C.SDL_RegisterEvents(1)
	if uint32(kind) == ^uint32(0) {
		kind = 0
	}
	w.frameWake = &FrameWake{kind: kind}
	return w.frameWake
}

// Notify posts at most one outstanding wake. The platform post is thread-safe.
// A failed or filtered post must not leave the coalescing flag wedged.
func (f *FrameWake) Notify() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.stopped && f.kind != 0 && f.queued.CompareAndSwap(false, true) {
		ok := false
		if f.host != nil {
			ok = f.host.wake()
		} else {
			ok = C.post_frame_wake(f.kind) == 1
		}
		if !ok {
			f.queued.Store(false)
		}
	}
}

func (f *FrameWake) stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = true
	f.host = nil
	f.queued.Store(false)
}
