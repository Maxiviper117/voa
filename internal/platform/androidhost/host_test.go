package androidhost

import (
	"context"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
)

type drawable struct {
	refs             atomic.Int32
	posts            atomic.Int32
	started, release chan struct{}
}

func newDrawable() *drawable { d := &drawable{}; d.refs.Store(1); return d }
func (d *drawable) Retain() {
	if d.refs.Add(1) <= 1 {
		panic("retained dead surface")
	}
}
func (d *drawable) Release() {
	if d.refs.Add(-1) < 0 {
		panic("surface released twice")
	}
}
func (d *drawable) Submit(s *ownraster.Surface, r []image.Rectangle) (int, error) {
	if d.refs.Load() < 1 {
		panic("post without lease")
	}
	if d.started != nil {
		close(d.started)
		<-d.release
	}
	n := 0
	for _, x := range r {
		n += x.Dx() * x.Dy()
	}
	d.posts.Add(1)
	return n, nil
}
func info(epoch uint64) androidsurface.Info {
	return androidsurface.Info{Epoch: epoch, Width: 100, Height: 80, Density: 2}
}
func submit(t *testing.T, h *Host, epoch uint64) {
	t.Helper()
	h.SyncCPU()
	pixels, ok, e := h.SubmitCPU(epoch, ownraster.New(100, 80), nil)
	if e != nil || !ok || pixels != 8000 {
		t.Fatal(pixels, ok, e)
	}
}

func TestAndroidHostContract(t *testing.T) {
	h := New(120)
	defer h.Stop()
	report := map[string]int{}
	need := func(name string, ok bool) {
		t.Helper()
		if !ok {
			t.Fatal(name)
		}
		report[name] = 1
	}
	h.UseLogicalInput()
	old := newDrawable()
	need("Suspended", h.Suspended() && h.RefreshRate() == 120 && !h.Touch(1, 1, 7, 20, 30))
	need("Attach", h.Attach(info(1), old) && h.NeedsRedraw())
	need("BeforePresent", !h.Touch(1, 1, 7, 20, 30) && h.PollControl(0).Kind == 0)
	submit(t, h, 1)
	need("AfterPresent", h.Touch(1, 1, 7, 20, 30) && !h.NeedsRedraw())
	need("CoalescedMove", h.Touch(1, 1, 6, 26, 36) && h.Touch(1, 1, 6, 28, 38) && h.Touch(1, 1, 2, 30, 40))
	d, m, u := h.PollControl(0), h.PollLatestControl(0), h.PollControl(0)
	need("LogicalOrdered", d.Kind == 7 && d.X == 10 && d.Y == 15 && d.PointerID == 1 && m.Kind == 6 && m.X == 14 && m.Y == 19 && u.Kind == 2 && u.X == 15 && u.Y == 20 && h.PollControl(0).Kind == 0)
	need("SecondaryReleaseRejected", !h.Touch(1, 2, 2, 24, 34))
	// Exposure starts a new receipt even on the same native surface.
	ticket, ok := h.Redraw(1)
	need("ExposureLatched", ok && h.NeedsRedraw())
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	need("ExposureWaits", !h.WaitRedraw(ctx, 1, ticket))
	submit(t, h, 1)
	need("ExposureReceipt", h.WaitRedraw(t.Context(), 1, ticket) && !h.NeedsRedraw())

	// A second exposure arriving during a same-epoch post is not acknowledged
	// by that post. Only its captured ticket may be retired.
	old.started, old.release = make(chan struct{}), make(chan struct{})
	t1, _ := h.Redraw(1)
	post := make(chan bool, 1)
	go func() {
		_, accepted, e := h.SubmitCPU(1, ownraster.New(100, 80), nil)
		post <- accepted && e == nil
	}()
	<-old.started
	t2, ok := h.Redraw(1)
	need("ExposureDuringPost", ok && t2 > t1)
	close(old.release)
	need("OldTicketOnly", <-post && h.WaitRedraw(t.Context(), 1, t1) && h.NeedsRedraw())
	nextCtx, nextCancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer nextCancel()
	need("NewTicketWaits", !h.WaitRedraw(nextCtx, 1, t2))
	old.started, old.release = nil, nil
	submit(t, h, 1)
	need("NewTicketReceipt", h.WaitRedraw(t.Context(), 1, t2) && !h.NeedsRedraw())

	// Hold an actual renderer lease while attaching a newer same-size surface.
	old.started, old.release = make(chan struct{}), make(chan struct{})
	h.Redraw(1)
	stale := make(chan bool, 1)
	go func() {
		_, accepted, e := h.SubmitCPU(1, ownraster.New(100, 80), []image.Rectangle{image.Rect(0, 0, 100, 80)})
		stale <- !accepted && e == nil
	}()
	<-old.started
	newer := newDrawable()
	need("Replacement", h.Attach(info(2), newer) && h.NeedsRedraw() && old.refs.Load() == 1)
	need("OldInputRejected", !h.Touch(1, 1, 7, 20, 30) && !h.Touch(2, 1, 7, 20, 30))
	close(old.release)
	need("StalePostRejected", <-stale && old.refs.Load() == 0 && h.NeedsRedraw())
	submit(t, h, 2)
	need("NewEpochPresented", !h.NeedsRedraw() && h.Touch(2, 3, 7, 12, 18))
	d = h.PollControl(0)
	need("NewTouch", d.Kind == 7 && d.PointerID == 3)
	// Retiring a pressed contact must cancel, not release at a new location.
	third := newDrawable()
	need("ResizeCancels", h.Attach(info(3), third) && !h.Touch(3, 3, 2, 90, 70))
	submit(t, h, 3)
	need("CancelBeforeInput", h.PollControl(0).Kind == 11 && h.PollControl(0).Kind == 0)
	// Flood without ordered consumption: bounded admission and cancel.
	for i := 0; i < inputCapacity/2; i++ {
		if !h.Touch(3, 4, 7, 20, 30) || !h.Touch(3, 4, 2, 20, 30) {
			t.Fatal("capacity rejected too early", i)
		}
	}
	need("OverflowCancel", !h.Touch(3, 4, 7, 20, 30) && h.PollControl(0).Kind == 11 && !h.Touch(3, 4, 2, 20, 30) && h.PollControl(0).Kind == 0)

	// Destroy drains an in-flight lease, not just the base reference.
	third.started, third.release = make(chan struct{}), make(chan struct{})
	h.Redraw(3)
	inFlight := make(chan bool, 1)
	go func() {
		_, ok, e := h.SubmitCPU(3, ownraster.New(100, 80), []image.Rectangle{image.Rect(0, 0, 100, 80)})
		inFlight <- !ok && e == nil
	}()
	<-third.started
	detached := make(chan struct{})
	go func() { h.Detach(3); close(detached) }()
	select {
	case <-detached:
		t.Fatal("destroy returned during native read")
	case <-time.After(10 * time.Millisecond):
	}
	need("DrainPending", h.Suspended() && third.refs.Load() == 1)
	close(third.release)
	<-detached
	need("DestroyDrained", <-inFlight && third.refs.Load() == 0 && h.Suspended())
	h.Stop()
	need("Close", h.PollControl(0).Kind == 1)
	invalid := newDrawable()
	need("ClosedRejects", !h.Attach(info(4), invalid) && invalid.refs.Load() == 0)
	if dir := os.Getenv("VOA_ANDROID_APP_HOST_REPORT"); dir != "" {
		b, _ := json.Marshal(report)
		if e := os.WriteFile(filepath.Join(dir, "android-app-host.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%d Android native host checks", len(report))
}
