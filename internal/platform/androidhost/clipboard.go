package androidhost

import (
	"time"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/internal/scene"
)

type clipboardLane struct {
	intent                   *scene.ControlInput
	intentOrder, intentToken uint64
	request                  *scene.ClipboardRequest
	taken                    bool
	result                   *scene.ControlInput
	resultOrder              uint64
	notify                   func()
}

// ObserveClipboard notifies the native UI lane of an explicit actor request.
// The callback runs on the render owner, outside the host mutex.
func (h *Host) ObserveClipboard(notify func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clip.notify = notify
}

// ClipboardAction queues an explicit native context-menu or hardware shortcut
// against the presented editor connection. No OS clipboard I/O takes place
// until the actual app actor returns its correlated ClipboardRequest.
func (h *Host) ClipboardAction(token uint64, key int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.clipboardActionLocked(token, key)
}

func (h *Host) clipboardActionLocked(token uint64, key int) bool {
	if h.closed || !h.available || !h.ime.active || h.ime.token != token ||
		(key != 'c' && key != 'x' && key != 'v' && key != 'a') || h.clip.intent != nil || h.clip.request != nil || h.clip.result != nil {
		return false
	}
	h.dead = deadKey{}
	e := scene.ControlInput{Kind: 5, Ctrl: true, Key: key, At: time.Now()}
	h.order++
	h.clip.intent = &e
	h.clip.intentOrder = h.order
	h.clip.intentToken = token
	h.wake.Notify()
	return true
}

// RequestClipboard accepts the actual actor's one-shot clipboard intent.
// The UI callback must take and complete the same ID, including failures.
func (h *Host) RequestClipboard(r scene.ClipboardRequest) {
	if r.ID == 0 {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	// A newly emitted actor request supersedes its old pending ID. A result
	// from a retired ID cannot mutate the new actor editor.
	h.clip.request = &r
	h.clip.taken = false
	h.clip.result = nil
	notify := h.clip.notify
	if notify == nil || !h.available || !h.ime.active || len(r.Text) > scene.MaxClipboardBytes || !utf8.ValidString(r.Text) {
		h.completeClipboardLocked(r.ID, false, "")
		notify = nil
	}
	h.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// TakeClipboardRequest transfers the request to the serialized OS UI owner
// only once. It does not authorize any unrelated clipboard access.
func (h *Host) TakeClipboardRequest() (scene.ClipboardRequest, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.clip.request == nil || h.clip.taken {
		return scene.ClipboardRequest{}, false
	}
	if !h.available || !h.ime.active {
		h.completeClipboardLocked(h.clip.request.ID, false, "")
		return scene.ClipboardRequest{}, false
	}
	h.clip.taken = true
	return *h.clip.request, true
}

// CompleteClipboard records an exact, one-shot native result. The app actor
// alone decides whether a confirmed cut/paste may edit its current snapshot.
func (h *Host) CompleteClipboard(id uint64, success bool, text string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.clip.request == nil || h.clip.request.ID != id || !h.clip.taken {
		return false
	}
	if !h.available || !h.ime.active || len(text) > scene.MaxClipboardBytes || !utf8.ValidString(text) {
		success = false
	}
	h.completeClipboardLocked(id, success, text)
	return true
}
func (h *Host) completeClipboardLocked(id uint64, success bool, text string) {
	if !success || h.clip.request.Write {
		text = ""
	}
	h.order++
	h.clip.result = &scene.ControlInput{Kind: scene.ClipboardResultKind, ClipboardID: id, ClipboardOK: success, Text: text, At: time.Now()}
	h.clip.resultOrder = h.order
	h.clip.request = nil
	h.clip.taken = false
	h.wake.Notify()
}
func (h *Host) retireClipboardLocked() {
	h.clip.intent = nil
	if h.clip.request != nil {
		h.completeClipboardLocked(h.clip.request.ID, false, "")
	}
}

// popClipboardLocked considers all native ordered lanes before dispatching an
// intent or result. Focus loss and cancellation are handled by the lifecycle
// lane first; an old token cannot trigger a shortcut on another editor.
func (h *Host) popClipboardLocked(before uint64) (scene.ControlInput, bool) {
	if h.clip.intent != nil && h.clip.intentOrder < before && (h.clip.result == nil || h.clip.intentOrder < h.clip.resultOrder) {
		e, token := *h.clip.intent, h.clip.intentToken
		h.clip.intent = nil
		if h.ime.active && h.ime.token == token {
			return e, true
		}
	}
	if h.clip.result != nil && h.clip.resultOrder < before {
		e := *h.clip.result
		h.clip.result = nil
		return e, true
	}
	return scene.ControlInput{}, false
}
