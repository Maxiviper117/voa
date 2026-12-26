// Package androidhost connects the actual Voa nativehost app loop to
// Android SurfaceView lifecycle, ordered primary touch and CPU presentation.
// Lifecycle and input callbacks arrive on the UI lane; rendering stays on
// the attached Java worker / native render owner.
package androidhost

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"sync"
	"time"

	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
	"github.com/Maxiviper117/voa/internal/platform/cpupresent"
	"github.com/Maxiviper117/voa/internal/platform/display"
	"github.com/Maxiviper117/voa/internal/scene"
)

const inputCapacity = 256

type notifier chan struct{}

func (n notifier) Notify() {
	select {
	case n <- struct{}{}:
	default:
	}
}

type queuedInput struct {
	epoch, order     uint64
	input            scene.ControlInput
	editorGeneration uint64 // only IME-origin key events
	editorSession    uint64 // physical composed text must stay with the same editor
	physicalSpace    bool   // classify against the actor focus after earlier queued events
}

// Host owns the UI callback mailbox and render-owner surface adapter. The
// lifecycle mutex is never held across a native lock/post or drain wait.
type Host struct {
	surface                           androidsurface.Owner
	presenter                         *androidsurface.Presenter
	closeOnce                         sync.Once
	mu                                sync.Mutex
	info                              androidsurface.Info
	available, closed, logical        bool
	metrics                           display.Metrics
	refresh                           int
	redraw, postedRedraw, postedEpoch uint64
	changed                           chan struct{}
	wake                              notifier
	queue                             [inputCapacity]queuedInput
	queueHead, queueCount             int
	order                             uint64
	ime                               imeLane
	access                            accessibilityLane
	dead                              deadKey
	focusLost, focusRetired           bool
	clip                              clipboardLane
	touchActive, cancelPending        bool
	touchID                           uint64
	err                               error
}

// New initializes a suspended host. SurfaceHolder callbacks attach a native
// drawable later; a running app actor can remain alive while it is detached.
func New(refresh int) *Host {
	if refresh < 24 || refresh > 480 {
		refresh = 60
	}
	h := &Host{refresh: refresh, metrics: display.NewMetrics(1, 1, 1, 1, 1), changed: make(chan struct{}), wake: make(notifier, 1)}
	h.presenter = androidsurface.NewPresenter(&h.surface)
	return h
}
func (h *Host) signalLocked() {
	close(h.changed)
	h.changed = make(chan struct{})
	h.wake.Notify()
}
func (h *Host) invalidateLocked() {
	h.redraw++
	h.signalLocked()
}

// A pointer cancel must not discard accepted unrelated physical key events.
func (h *Host) cancelTouchesLocked() {
	if h.touchActive {
		h.cancelPending = true
	}
	kept := 0
	for i := 0; i < h.queueCount; i++ {
		q := h.queue[(h.queueHead+i)%inputCapacity]
		if q.input.PointerID != 0 {
			h.cancelPending = true
			continue
		}
		h.queue[(h.queueHead+kept)%inputCapacity] = q
		kept++
	}
	for i := kept; i < h.queueCount; i++ {
		h.queue[(h.queueHead+i)%inputCapacity] = queuedInput{}
	}
	h.queueCount = kept
	if kept == 0 {
		h.queueHead = 0
	}
	h.touchActive = false
	h.touchID = 0
}

// Lifecycle retirement also discards key events from the old native epoch.
func (h *Host) cancelInputLocked() {
	h.dead = deadKey{}
	h.cancelTouchesLocked()
	clear(h.queue[:])
	h.queueHead, h.queueCount = 0, 0
}
func (h *Host) readyLocked() bool {
	return h.available && !h.closed && h.postedEpoch == h.info.Epoch && h.postedRedraw == h.redraw
}

// Attach consumes an acquired ANativeWindow reference for a strictly newer
// native surface/resize epoch. Previous drawing may finish on its old lease
// but can never acknowledge the new epoch. UI callbacks are serialized.
func (h *Host) Attach(info androidsurface.Info, drawable androidsurface.Drawable) bool {
	return h.attach(info, drawable, false)
}

// Resize replaces a drawable within the same live SurfaceHolder lifecycle.
// A soft keyboard itself can resize the surface: preserve the current native
// connection and queued text while waiting for the exact new frame, otherwise
// closing it here would create a hide/resize/show loop.
func (h *Host) Resize(info androidsurface.Info, drawable androidsurface.Drawable) bool {
	return h.attach(info, drawable, true)
}

func (h *Host) attach(info androidsurface.Info, drawable androidsurface.Drawable, resize bool) bool {
	if drawable == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || !info.Valid() || info.Epoch <= h.info.Epoch {
		drawable.Release()
		return false
	}
	if !h.surface.Attach(info, drawable) {
		return false
	}
	h.cancelInputLocked()
	h.retireAccessibilityLocked()
	if !resize || !h.available {
		h.retireClipboardLocked()
		h.retireIMELocked()
	}
	h.info, h.available = info, true
	h.invalidateLocked()
	return true
}

// Detach retires exactly the callback's epoch and drains every preceding
// native drawing lease before returning to SurfaceHolder.surfaceDestroyed.
func (h *Host) Detach(epoch uint64) {
	h.mu.Lock()
	if h.available && h.info.Epoch == epoch {
		h.available = false
		h.retireAccessibilityLocked()
		h.retireClipboardLocked()
		h.retireIMELocked()
		h.cancelInputLocked()
		h.invalidateLocked()
	}
	h.mu.Unlock()
	h.surface.DetachAndWait(epoch)
}

// Stop closes input admission and waits for outstanding native surface reads.
// It is safe from the serialized UI lane or after the render loop has exited.
func (h *Host) Stop() {
	h.closeOnce.Do(func() {
		h.mu.Lock()
		h.closed = true
		h.available = false
		h.retireAccessibilityLocked()
		h.retireClipboardLocked()
		h.retireIMELocked()
		h.cancelInputLocked()
		h.signalLocked()
		h.mu.Unlock()
		h.surface.Close()
	})
}

// RetirePresentation revokes all native context belonging to the rejected
// presentation while retaining the real surface and the last posted pixels.
func (h *Host) RetirePresentation() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.retireAccessibilityLocked()
	h.retireClipboardLocked()
	h.retireIMELocked()
	h.cancelInputLocked()
	h.cancelPending = false // the actor explicitly cancels its own interactions
	h.invalidateLocked()
	ime, access := h.ime.notify, h.access.notify
	h.mu.Unlock()
	if ime != nil {
		ime()
	}
	if access != nil {
		access()
	}
}

// Close is the shared app host teardown.
func (h *Host) Close() { h.Stop() }

// Redraw requests a latched native exposure. A ticket is acknowledged only
// by a successful post on the same drawable epoch at or after that ticket.
func (h *Host) Redraw(epoch uint64) (uint64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || !h.available || epoch != h.info.Epoch {
		return 0, false
	}
	h.invalidateLocked()
	return h.redraw, true
}

// WaitRedraw is for SurfaceHolder redraw callbacks; no UI lock is held while
// waiting and stale/destroyed epochs return false rather than a false receipt.
func (h *Host) WaitRedraw(ctx context.Context, epoch, ticket uint64) bool {
	if ticket == 0 {
		return false
	}
	for {
		h.mu.Lock()
		if h.closed || !h.available || h.info.Epoch != epoch {
			h.mu.Unlock()
			return false
		}
		if h.postedEpoch == epoch && h.postedRedraw >= ticket {
			h.mu.Unlock()
			return true
		}
		changed := h.changed
		h.mu.Unlock()
		select {
		case <-ctx.Done():
			return false
		case <-changed:
		}
	}
}

// SyncCPU commits the current render-owner metrics, without touching native
// pixels. Window.Metrics thereafter reports these exact physical/DIP units.
func (h *Host) SyncCPU() nativehost.CPUState {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.available || h.closed {
		return nativehost.CPUState{Metrics: h.metrics}
	}
	m, ok := h.info.Metrics()
	if !ok {
		return nativehost.CPUState{Metrics: h.metrics}
	}
	h.metrics = m
	return nativehost.CPUState{Metrics: m, Epoch: h.info.Epoch, Available: true, Redraw: !h.readyLocked()}
}

// SubmitCPU calls the concrete native ANativeWindow presenter on the render
// owner. Old posts, deferred locks and exposures during a post cannot clear
// the latest redraw or admit input prematurely.
func (h *Host) SubmitCPU(epoch uint64, s *ownraster.Surface, damage []image.Rectangle) (int, bool, error) {
	h.mu.Lock()
	if h.closed || !h.available || epoch != h.info.Epoch {
		h.mu.Unlock()
		return 0, false, nil
	}
	version := h.redraw
	forceFull := !h.readyLocked()
	h.mu.Unlock()
	if forceFull {
		h.presenter.Invalidate()
	}
	result, e := h.presenter.Present(epoch, s, damage)
	if errors.Is(e, androidsurface.ErrStale) || errors.Is(e, cpupresent.ErrDeferred) {
		return result.TransferredPixels, false, nil
	}
	if e != nil {
		return 0, false, e
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || !h.available || h.info.Epoch != epoch || !result.Presented {
		return result.TransferredPixels, false, nil
	}
	changed := h.postedEpoch != epoch || h.postedRedraw != version
	h.postedEpoch, h.postedRedraw = epoch, version
	h.access.post++
	if changed {
		h.signalLocked()
	}
	return result.TransferredPixels, true, nil
}

// Touch accepts a primary contact only after its exact surface epoch has
// been presented. Kind is the existing control protocol: 7 press, 6 move,
// 2 release, 11 cancel. Coordinates are native physical pixels.
func (h *Host) Touch(epoch, id uint64, kind int, x, y float64) bool {
	if id == 0 || math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || !h.available || epoch != h.info.Epoch {
		return false
	}
	if kind == 11 {
		if h.touchActive && h.touchID == id {
			h.cancelTouchesLocked()
			h.wake.Notify()
			return true
		}
		return false
	}
	if !h.readyLocked() {
		h.cancelTouchesLocked()
		h.wake.Notify()
		return false
	}
	switch kind {
	case 7:
		h.dead = deadKey{}
		if h.touchActive {
			h.cancelTouchesLocked()
		}
		h.touchActive, h.touchID = true, id
	case 6, 2:
		if !h.touchActive || h.touchID != id {
			return false
		}
	default:
		return false
	}
	e := scene.ControlInput{Kind: kind, PointerID: id, PointerType: scene.PointerTouch, Primary: true, X: x, Y: y, At: time.Now()}
	// Coalesce only adjacent moves from this contact, never across edge
	// events. Queue overflow retires the incomplete interaction.
	if kind == 6 && h.queueCount > 0 {
		last := &h.queue[(h.queueHead+h.queueCount-1)%inputCapacity]
		if last.epoch == epoch && last.input.Kind == 6 && last.input.PointerID == id && (h.ime.queued == nil || h.ime.order < last.order) && (len(h.ime.limited.pending) == 0 || h.ime.limited.pending[len(h.ime.limited.pending)-1].order < last.order) && (h.clip.intent == nil || h.clip.intentOrder < last.order) && (h.clip.result == nil || h.clip.resultOrder < last.order) {
			last.input = e
			h.wake.Notify()
			return true
		}
	}
	if h.queueCount >= inputCapacity {
		h.cancelTouchesLocked()
		h.wake.Notify()
		return false
	}
	h.order++
	h.queue[(h.queueHead+h.queueCount)%inputCapacity] = queuedInput{epoch: epoch, order: h.order, input: e}
	h.queueCount++
	if kind == 2 {
		h.touchActive = false
		h.touchID = 0
	}
	h.wake.Notify()
	return true
}

func (h *Host) poll(timeout int) scene.ControlInput {
	deadline := time.NewTimer(time.Duration(max(0, timeout)) * time.Millisecond)
	defer deadline.Stop()
	for {
		h.mu.Lock()
		if h.closed || h.err != nil {
			h.mu.Unlock()
			return scene.ControlInput{Kind: 1}
		}
		if h.readyLocked() {
			if h.focusLost {
				h.focusLost = false
				h.mu.Unlock()
				return scene.ControlInput{Kind: 8, At: time.Now()}
			}
			if h.cancelPending {
				h.cancelPending = false
				h.mu.Unlock()
				return scene.ControlInput{Kind: 11, At: time.Now()}
			}
			before := ^uint64(0)
			if h.queueCount > 0 {
				before = h.queue[h.queueHead].order
			}
			if h.ime.queued != nil && h.ime.order < before {
				before = h.ime.order
			}
			if e, ok := h.popClipboardLocked(before); ok {
				h.mu.Unlock()
				return e
			}
			if h.ime.queued != nil && (h.queueCount == 0 || h.ime.order < h.queue[h.queueHead].order) {
				e, ok := h.popIMELocked()
				h.mu.Unlock()
				if ok {
					return e
				}
				continue
			}
			if h.queueCount > 0 {
				q := h.queue[h.queueHead]
				h.queue[h.queueHead] = queuedInput{}
				h.queueHead = (h.queueHead + 1) % inputCapacity
				h.queueCount--
				if h.queueCount == 0 {
					h.queueHead = 0
				}
				current := q.epoch == h.info.Epoch && (q.editorGeneration == 0 || (h.ime.active && q.editorGeneration == h.ime.generation)) && (q.editorSession == 0 || (h.ime.active && q.editorSession == h.ime.session))
				if current {
					current = h.accessibilityCurrentLocked(q.input)
				}
				if current && q.physicalSpace {
					if h.ime.active {
						q.input.Kind, q.input.Key, q.input.Text = 4, 0, " "
					} else {
						q.input.Kind, q.input.Key, q.input.Text = 5, 32, ""
					}
				}
				if current && h.logical && q.input.PointerID != 0 {
					q.input.X, q.input.Y = h.metrics.NativeToLogical(q.input.X, q.input.Y)
				}
				h.mu.Unlock()
				if current {
					return q.input
				}
				continue
			}
		}
		h.mu.Unlock()
		if timeout <= 0 {
			return scene.ControlInput{}
		}
		select {
		case <-h.wake:
			return scene.ControlInput{}
		case <-deadline.C:
			return scene.ControlInput{}
		}
	}
}

// UseLogicalInput selects DIPs for the app actor and its presented hit geometry.
func (h *Host) UseLogicalInput() { h.mu.Lock(); h.logical = true; h.mu.Unlock() }

// Metrics returns the same committed drawable metrics used by the painter.
func (h *Host) Metrics() display.Metrics { h.mu.Lock(); defer h.mu.Unlock(); return h.metrics }

// PollDisplayMetrics is unnecessary because SurfaceHolder supplies size/density.
func (h *Host) PollDisplayMetrics() {}

// RefreshRate returns the Activity display refresh hint.
func (h *Host) RefreshRate() int { return h.refresh }

// Suspended reports whether a drawable is currently available.
func (h *Host) Suspended() bool { h.mu.Lock(); defer h.mu.Unlock(); return !h.available || h.closed }

// NeedsRedraw reports an unacknowledged surface epoch or exposure.
func (h *Host) NeedsRedraw() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.available && !h.closed && !h.readyLocked()
}

// WakeNotifier is thread safe and never blocks actor publication.
func (h *Host) WakeNotifier() nativehost.Wake { return h.wake }

// SetLiveFrame is unnecessary: Android resize/redraw callbacks wake the
// separate render lane instead of running a modal desktop resize loop.
func (h *Host) SetLiveFrame(func()) func() { return func() {} }

// PumpLifecycle observes stop without consuming ordered user input.
func (h *Host) PumpLifecycle() (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed, h.err
}

// PollControl waits for a native event or advisory wake.
func (h *Host) PollControl(timeout int) scene.ControlInput { return h.poll(timeout) }

// PollLatestControl uses the same FIFO and adjacent-move coalescing.
func (h *Host) PollLatestControl(timeout int) scene.ControlInput { return h.poll(timeout) }

// EventError reports a terminal host failure, if any.
func (h *Host) EventError() error { h.mu.Lock(); defer h.mu.Unlock(); return h.err }

// SetDropZones rejects unsupported native file/text targets explicitly.
func (h *Host) SetDropZones(z []scene.DropZone) error {
	if len(z) > 0 {
		return fmt.Errorf("Android native drop not implemented")
	}
	return nil
}

// CompleteDrop cannot be called for a valid native Android drop yet.
func (h *Host) CompleteDrop(uint64, bool) {}

var _ nativehost.Window = (*Host)(nil)
var _ nativehost.CPUDrawable = (*Host)(nil)
