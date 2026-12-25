// Package androidsurface manages Android native drawable epochs and CPU
// transfers of Voa's own opaque ARGB raster. UI callbacks transfer a native
// reference; a separate rendering owner presents using an independent lease.
package androidsurface

import (
	"errors"
	"fmt"
	"image"
	"sync"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/cpupresent"
	"github.com/Maxiviper117/voa/internal/platform/display"
)

// ErrStale identifies a retired drawable. An old surface may have been posted
// while being detached, but that frame must not publish current hit geometry.
var ErrStale = errors.New("Android drawable epoch retired")

// Drawable represents an acquired reference to a native Android window.
// Retain and Release are thread-safe refcount operations. Submit runs only
// on the rendering owner thread; it completes source reads synchronously.
// The native Android implementation uses ANativeWindow_lock/unlockAndPost.
type Drawable interface {
	Retain()
	Release()
	Submit(*ownraster.Surface, []image.Rectangle) (int, error)
}

// Info describes one SurfaceHolder callback epoch. Dimensions are actual
// content framebuffer pixels; Density is Android pixels per DIP.
type Info struct {
	Epoch         uint64
	Width, Height int
	Density       float64
}

// Valid rejects impossible or unknown window geometry.
func (i Info) Valid() bool {
	return i.Epoch != 0 && cpupresent.ValidDimensions(i.Width, i.Height) && display.ValidScale(i.Density)
}

// Metrics uses Android native physical pointer coordinates and content
// density with exactly the same DIP conversion as desktop Voa.
func (i Info) Metrics() (display.Metrics, bool) {
	if !i.Valid() {
		return display.Metrics{}, false
	}
	return display.NewMetrics(i.Width, i.Height, i.Width, i.Height, i.Density), true
}

type entry struct {
	info                  Info
	drawable              Drawable
	leases                int
	retired, baseReleased bool
	drained               chan struct{}
}

// Owner is safe to use from the native lifecycle callback and rendering
// threads. It never holds the lifecycle mutex during a blocking native lock
// or post. Android's destruction callback must use DetachAndWait to ensure
// all native drawing/references are drained before returning.
type Owner struct {
	mu      sync.Mutex
	last    uint64
	active  *entry
	entries map[uint64]*entry
	closed  bool
}

// Attach consumes one already acquired reference, including on a rejected
// attach. Each surfaceCreated/surfaceChanged supplies a strictly newer epoch
// (including same-size replacements). It never waits for an old post.
func (o *Owner) Attach(info Info, window Drawable) bool {
	if window == nil {
		return false
	}
	o.mu.Lock()
	if o.closed || !info.Valid() || info.Epoch <= o.last {
		o.mu.Unlock()
		window.Release()
		return false
	}
	old := o.active
	if old != nil {
		old.retired = true
	}
	e := &entry{info: info, drawable: window, drained: make(chan struct{})}
	o.active = e
	o.last = info.Epoch
	if o.entries == nil {
		o.entries = make(map[uint64]*entry)
	}
	o.entries[info.Epoch] = e
	o.mu.Unlock()
	if old != nil {
		o.dropBase(old)
	}
	return true
}
func (o *Owner) finishLocked(e *entry) {
	if e.retired && e.baseReleased && e.leases == 0 {
		delete(o.entries, e.info.Epoch)
		close(e.drained)
	}
}
func (o *Owner) dropBase(e *entry) {
	e.drawable.Release()
	o.mu.Lock()
	e.baseReleased = true
	o.finishLocked(e)
	o.mu.Unlock()
}

// DetachAndWait retires exactly the supplied epoch; an old destruction
// callback cannot detach a newer drawable. On the serialized lifecycle lane,
// wait until **every** lease at or before that epoch is drained (including
// the preceding same-window resize). Android requires drawing to have stopped
// before surfaceDestroyed/onNativeWindowDestroyed returns. No lifecycle mutex
// is held while waiting, and no new lease can acquire the retired epoch.
// A stale detach may drain remaining old leases without touching a newer one.
func (o *Owner) DetachAndWait(epoch uint64) bool {
	if epoch == 0 {
		return false
	}
	o.mu.Lock()
	if epoch > o.last {
		o.mu.Unlock()
		return false
	}
	var old *entry
	if o.active != nil && o.active.info.Epoch == epoch {
		old = o.active
		old.retired = true
		o.active = nil
	}
	wait := make([]<-chan struct{}, 0, len(o.entries))
	for id, e := range o.entries {
		if id <= epoch && e.retired {
			wait = append(wait, e.drained)
		}
	}
	o.mu.Unlock()
	if old != nil {
		o.dropBase(old)
	}
	for _, ch := range wait {
		<-ch
	}
	return old != nil
}

// Close permanently retires the owner and drains all native leases before
// returning. Invoke from the serialized lifecycle lane, not the renderer.
func (o *Owner) Close() {
	o.mu.Lock()
	old := o.active
	if old != nil {
		old.retired = true
	}
	o.active = nil
	o.closed = true
	wait := make([]<-chan struct{}, 0, len(o.entries))
	for _, e := range o.entries {
		wait = append(wait, e.drained)
	}
	o.mu.Unlock()
	if old != nil {
		o.dropBase(old)
	}
	for _, ch := range wait {
		<-ch
	}
}

// Snapshot returns the current physical viewport and density (no handle).
func (o *Owner) Snapshot() (Info, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.active == nil {
		return Info{}, false
	}
	return o.active.info, true
}
func (o *Owner) lease(epoch uint64) (*entry, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.active == nil || o.active.info.Epoch != epoch {
		return nil, false
	}
	e := o.active
	e.drawable.Retain()
	e.leases++
	return e, true
}
func (o *Owner) release(e *entry) {
	// Native refcount access itself must finish before a destructor wakes.
	e.drawable.Release()
	o.mu.Lock()
	e.leases--
	o.finishLocked(e)
	o.mu.Unlock()
}
func (o *Owner) current(epoch uint64) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.active != nil && o.active.info.Epoch == epoch
}

// Result distinguishes completed source transfer from a frame current at
// the presentation boundary. A stale in-flight transfer is not published.
type Result struct {
	Epoch             uint64
	TransferredPixels int
	Presented         bool
}

// Presenter is confined to the renderer owner. It uses exactly the same
// CPU damage/invalidation contract as the native desktop renderer.
type Presenter struct {
	owner *Owner
	epoch uint64
	frame cpupresent.Presentation
}

// NewPresenter binds a renderer owner to the Android lifecycle mailbox.
func NewPresenter(owner *Owner) *Presenter { return &Presenter{owner: owner} }

// Invalidate requests a full repaint, e.g. after exposure.
func (p *Presenter) Invalidate() { p.frame.Invalidate() }

// Present consumes ownraster pixels and exact damage for the captured epoch.
// The renderer builds the frame using Snapshot first. The lease prevents
// use-after-release even if SurfaceDestroyed races with a blocking post.
// A replacement at the same size invalidates the previous damage baseline.
func (p *Presenter) Present(epoch uint64, s *ownraster.Surface, dirty []image.Rectangle) (Result, error) {
	result := Result{Epoch: epoch}
	if p.owner == nil {
		return result, fmt.Errorf("Android drawable owner missing")
	}
	e, ok := p.owner.lease(epoch)
	if !ok {
		// A stale request cannot invalidate an already-current drawable.
		return result, ErrStale
	}
	defer p.owner.release(e)
	if p.epoch != epoch {
		p.Invalidate()
		p.epoch = epoch
	}
	if s == nil || s.W != e.info.Width || s.H != e.info.Height {
		p.Invalidate()
		return result, cpupresent.ErrDeferred
	}
	n, err := p.frame.Submit(s, dirty, e.drawable.Submit)
	result.TransferredPixels = n
	// Even a successful post can be stale if a new native surface arrived.
	if !p.owner.current(epoch) {
		p.Invalidate()
		return result, ErrStale
	}
	if err != nil {
		return result, err
	}
	result.Presented = true
	return result, nil
}
