package androidhost

import (
	"github.com/Maxiviper117/voa/internal/platform/imeowner"
	"github.com/Maxiviper117/voa/internal/scene"
)

// IMEOperation identifies one synchronous Android InputConnection operation.
type IMEOperation int

// These wire values are shared with the Android bridge.
const (
	IMEBegin IMEOperation = iota + 1
	IMEEnd
	IMESelection
	IMERegion
	IMECompose
	IMECommit
	IMEFinish
	IMEDelete
	IMEDeleteCodePoints
)

// IMEState is the current native-local UTF-16 query snapshot. Token changes
// retire an InputConnection even if the underlying editor generation survives.
type IMEState struct {
	Token        uint64
	Active, Full bool
	Depth        int
	View         imeowner.View
}

type imeLane struct {
	owner                                  imeowner.Owner
	token, generation, session             uint64
	depth                                  int
	active                                 bool
	queued                                 *scene.ControlInput
	order                                  uint64
	dispatchedGeneration, dispatchedSerial uint64
	notify                                 func()
	limited                                limitedLane
}

func (h *Host) retireIMELocked() {
	notify, token := h.ime.notify, h.ime.token
	h.ime = imeLane{notify: notify, token: token + 1}
}

// ObserveIME registers a render-owner callback. It must only enqueue a UI
// notification, not block on UI callbacks. The host does not call it locked.
func (h *Host) ObserveIME(notify func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ime.notify = notify
}

// SetIMEFocus receives only presented actor snapshots. An exposure or replaced
// native drawable cannot open a context until its exact frame is acknowledged.
func (h *Host) SetIMEFocus(f scene.IMEFocus) bool {
	h.mu.Lock()
	if !h.readyLocked() || ((h.focusRetired || h.focusLost) && f.Generation != 0) {
		h.mu.Unlock()
		return true
	}
	if f.Generation == 0 {
		h.focusRetired = false
	}
	receipt := h.ime.owner.Present(f)
	if receipt == imeowner.Opened || receipt == imeowner.Reset || receipt == imeowner.Closed {
		if h.dead.source != 0 || f.Session != h.ime.session || f.Generation == 0 {
			h.dead = deadKey{}
		}
		h.retireClipboardLocked()
		h.ime.token++
		h.ime.depth = 0
		h.ime.limited = limitedLane{}
		h.ime.queued = nil
		h.ime.dispatchedGeneration, h.ime.dispatchedSerial = 0, 0
	}
	h.ime.active = h.ime.owner.Active()
	if receipt != imeowner.Ignored {
		h.ime.generation, h.ime.session = f.Generation, f.Session
		if !h.ime.active {
			h.ime.generation, h.ime.session = 0, 0
			h.dead = deadKey{}
		}
	}
	// A generation can be offered without a disclosed document. Active
	// does not imply that range-based queries or edits are permitted.
	notify := h.ime.notify
	if receipt == imeowner.Acknowledged {
		h.takeIMELocked()
	}
	h.mu.Unlock()
	if receipt != imeowner.Ignored && notify != nil {
		notify()
	}
	return true
}

// IMESnapshot returns a synchronous, detached native shadow, never a cloned
// application model. Private/cropped documents have no full query view.
func (h *Host) IMESnapshot() IMEState {
	h.mu.Lock()
	defer h.mu.Unlock()
	v, full := h.ime.owner.Query()
	active := h.available && !h.closed && h.ime.active
	if !active {
		v = imeowner.View{}
		full = false
	}
	return IMEState{Token: h.ime.token, Active: active, Full: full, Depth: h.ime.depth, View: v}
}

func (h *Host) takeIMELocked() {
	if h.ime.queued != nil {
		return
	}
	order := uint64(0)
	if h.ime.owner.Blind() && len(h.ime.limited.pending) > 0 {
		p := h.ime.limited.pending[0]
		if h.ime.owner.QueuePrivate(p.update) {
			order = p.order
			h.ime.limited.pending[0] = limitedEntry{}
			h.ime.limited.pending = h.ime.limited.pending[1:]
		}
	}
	if e, ok := h.ime.owner.TakeUpdate(); ok {
		if order == 0 {
			h.order++
			order = h.order
		}
		h.ime.order = order
		h.ime.queued = &e
		h.wake.Notify()
	}
}

// EditIME normalizes Android's native synchronous UTF-16 operations via the
// common owner. Older InputConnections cannot touch the newly focused editor.
func (h *Host) EditIME(token uint64, op IMEOperation, text string, a, b int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.available || h.closed || !h.ime.active || token != h.ime.token {
		return false
	}
	h.dead = deadKey{}
	o := &h.ime.owner
	if o.Blind() {
		return h.editLimitedLocked(op, text, a, b)
	}
	ok := false
	switch op {
	case IMEBegin:
		ok = o.BeginBatch()
		if ok {
			h.ime.depth++
		}
	case IMEEnd:
		ok = o.EndBatch()
		if ok {
			h.ime.depth--
		}
	case IMESelection:
		ok = o.SetSelection(b, a) // Android start=anchor, end=cursor.
	case IMERegion:
		ok = o.SetComposingRegion(a, b)
	case IMECompose:
		ok = o.SetComposingText(text, a)
	case IMECommit:
		ok = o.CommitText(text, a)
	case IMEFinish:
		ok = o.FinishComposingText()
	case IMEDelete:
		ok = o.DeleteSurroundingText(a, b, false)
	case IMEDeleteCodePoints:
		ok = o.DeleteSurroundingText(a, b, true)
	}
	if ok {
		h.takeIMELocked()
	}
	return ok
}

func (h *Host) popIMELocked() (scene.ControlInput, bool) {
	if h.ime.queued == nil {
		return scene.ControlInput{}, false
	}
	e := *h.ime.queued
	h.ime.queued = nil
	if !h.ime.owner.MarkDispatched(e.IMEGeneration, e.IMESerial) {
		return scene.ControlInput{}, false
	}
	h.ime.dispatchedGeneration, h.ime.dispatchedSerial = e.IMEGeneration, e.IMESerial
	return e, true
}

// ResumeIMEInput is called by the actual app actor's render-owner barrier
// after the prior control receipt was rendered, not by a UI callback.
func (h *Host) ResumeIMEInput() {
	h.mu.Lock()
	receipt := h.ime.owner.ResumeAfterBarrier(h.ime.dispatchedGeneration, h.ime.dispatchedSerial)
	h.ime.dispatchedGeneration, h.ime.dispatchedSerial = 0, 0
	notify := h.ime.notify
	if receipt == imeowner.Reset {
		h.dead = deadKey{}
		h.retireClipboardLocked()
		h.ime.token++
		h.ime.depth = 0
		h.ime.limited = limitedLane{}
		h.ime.queued = nil
	}
	h.takeIMELocked()
	h.mu.Unlock()
	if receipt == imeowner.Reset && notify != nil {
		notify()
	}
}

// NativeFocusLost retires the platform connection and requests the actor's
// existing focus-loss/cancel transaction. Stale native edits cannot replay.
func (h *Host) NativeFocusLost() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.retireClipboardLocked()
	h.retireIMELocked()
	h.cancelInputLocked()
	h.retireAccessibilityLocked()
	h.access.blocked = true
	h.focusLost = true
	h.focusRetired = true
	h.wake.Notify()
}
