package androidsurface

import (
	"encoding/json"
	"errors"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/cpupresent"
)

type fixtureDrawable struct {
	refs     atomic.Int32
	submits  atomic.Int32
	mu       sync.Mutex
	last     image.Rectangle
	pixels   []uint32
	expand   bool
	deferred bool
	entered  chan struct{}
	release  chan struct{}
}

func fixture() *fixtureDrawable { w := &fixtureDrawable{}; w.refs.Store(1); return w }
func (w *fixtureDrawable) Retain() {
	if w.refs.Add(1) <= 1 {
		panic("retained dead drawable")
	}
}
func (w *fixtureDrawable) Release() {
	if w.refs.Add(-1) < 0 {
		panic("released dead drawable")
	}
}
func (w *fixtureDrawable) Submit(s *ownraster.Surface, damage []image.Rectangle) (int, error) {
	if w.refs.Load() <= 0 {
		panic("used freed drawable")
	}
	w.submits.Add(1)
	if w.entered != nil {
		close(w.entered)
		<-w.release
	}
	if w.refs.Load() <= 0 {
		panic("released during native post")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.deferred {
		return 0, cpupresent.ErrDeferred
	}
	var union image.Rectangle
	for _, r := range damage {
		union = union.Union(r)
	}
	if w.expand {
		union = image.Rect(0, 0, s.W, s.H)
	}
	w.last = union
	if len(w.pixels) != len(s.Pixels) {
		w.pixels = make([]uint32, len(s.Pixels))
	}
	for y := union.Min.Y; y < union.Max.Y; y++ {
		copy(w.pixels[y*s.W+union.Min.X:y*s.W+union.Max.X], s.Pixels[y*s.W+union.Min.X:y*s.W+union.Max.X])
	}
	return union.Dx() * union.Dy(), nil
}
func (w *fixtureDrawable) lastRect() image.Rectangle { w.mu.Lock(); defer w.mu.Unlock(); return w.last }
func info(epoch uint64, w, h int) Info               { return Info{epoch, w, h, 2.0} }

type outcome struct {
	result Result
	err    error
}

func submitAsync(p *Presenter, epoch uint64, f *ownraster.Surface, dirty []image.Rectangle) <-chan outcome {
	ch := make(chan outcome, 1)
	go func() { r, e := p.Present(epoch, f, dirty); ch <- outcome{r, e} }()
	return ch
}
func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case x := <-ch:
		return x
	case <-time.After(3 * time.Second):
		t.Fatal("lifecycle deadlock")
	}
	var zero T
	return zero
}
func waitDetached(t *testing.T, o *Owner) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := o.Snapshot(); !ok {
			return
		}
		runtime.Gosched()
	}
	t.Fatal("did not retire epoch")
}

type androidSurfaceReport struct {
	FirstFull, IdleSkip, PartialDamage, ExpandedDamage, InvalidDamage, DeferredRecovery,
	SameSizeEpoch, StaleAttachConsumed, StaleFrameRejected, ResizeWhileBlocked,
	LeaseSurvives, StalePostNotPublished, OldDestroySafe, DestroyDrains, PreviousResizeDrains,
	ClosedRejects, DensityValidated, ExactPixels bool
}

func TestAndroidSurfaceContract(t *testing.T) {
	var report androidSurfaceReport
	o := &Owner{}
	w := fixture()
	if !o.Attach(info(1, 8, 6), w) {
		t.Fatal("attach")
	}
	p := NewPresenter(o)
	f := ownraster.New(8, 6)
	f.Clear(0x123456)
	full := image.Rect(0, 0, 8, 6)
	r, err := p.Present(1, f, nil)
	if err != nil || !r.Presented || r.TransferredPixels != 48 || w.lastRect() != full {
		t.Fatal(r, err)
	}
	report.FirstFull = true
	r, err = p.Present(1, f, nil)
	if err != nil || !r.Presented || r.TransferredPixels != 0 || w.submits.Load() != 1 {
		t.Fatal("idle native post", r, err)
	}
	report.IdleSkip = true
	damage := image.Rect(2, 1, 4, 3)
	f.Fill(ownraster.Rect{X: 2, Y: 1, W: 2, H: 2}, 0xabcdef)
	r, err = p.Present(1, f, []image.Rectangle{damage})
	if err != nil || r.TransferredPixels != 4 || w.lastRect() != damage {
		t.Fatal(r, err)
	}
	report.PartialDamage = true
	for i, x := range f.Pixels {
		if w.pixels[i] != x {
			t.Fatal("different pixels", i, w.pixels[i], x)
		}
	}
	report.ExactPixels = true
	w.expand = true
	r, err = p.Present(1, f, []image.Rectangle{damage})
	if err != nil || r.TransferredPixels != 48 || w.lastRect() != full {
		t.Fatal("expanded transfer", r, err)
	}
	report.ExpandedDamage = true
	count := w.submits.Load()
	if r, err = p.Present(1, f, []image.Rectangle{image.Rect(-1, 0, 1, 1)}); err == nil || r.Presented || w.submits.Load() != count {
		t.Fatal("invalid damage sent")
	}
	report.InvalidDamage = true
	w.expand = false
	w.deferred = true
	if r, err = p.Present(1, f, []image.Rectangle{damage}); !errors.Is(err, cpupresent.ErrDeferred) || r.Presented {
		t.Fatal(r, err)
	}
	w.deferred = false
	if r, err = p.Present(1, f, []image.Rectangle{damage}); err != nil || r.TransferredPixels != 48 {
		t.Fatal("failed transfer retained baseline", r, err)
	}
	report.DeferredRecovery = true

	second := fixture()
	if !o.Attach(info(2, 8, 6), second) || w.refs.Load() != 0 {
		t.Fatal("same size replacement ref")
	}
	if r, err = p.Present(2, f, nil); err != nil || !r.Presented || r.TransferredPixels != 48 {
		t.Fatal("new epoch skipped full", r, err)
	}
	report.SameSizeEpoch = true
	old := fixture()
	if o.Attach(info(1, 8, 6), old) || old.refs.Load() != 0 {
		t.Fatal("old reference not consumed")
	}
	report.StaleAttachConsumed = true
	bad := fixture()
	badInfo := info(3, 8, 6)
	badInfo.Density = 0
	if o.Attach(badInfo, bad) || bad.refs.Load() != 0 {
		t.Fatal("density bad")
	}
	m, ok := (Info{Epoch: 6, Width: 1080, Height: 1920, Density: 2.625}).Metrics()
	lw, lh := m.LogicalSize()
	x, y := m.NativeToLogical(262.5, 525)
	if !ok || lw != 411 || lh != 731 || x != 100 || y != 200 {
		t.Fatal("Android DIP metrics", m, lw, lh, x, y)
	}
	report.DensityValidated = true
	if r, err = p.Present(1, f, nil); !errors.Is(err, ErrStale) || r.Presented {
		t.Fatal("old frame accepted", r, err)
	}
	report.StaleFrameRejected = true

	second.entered, second.release = make(chan struct{}), make(chan struct{})
	inflight := submitAsync(p, 2, f, []image.Rectangle{damage})
	receive(t, second.entered)
	third := fixture()
	attached := make(chan bool, 1)
	go func() { attached <- o.Attach(info(3, 8, 6), third) }()
	if !receive(t, attached) {
		t.Fatal("resize attach blocked")
	}
	report.ResizeWhileBlocked = true
	if second.refs.Load() != 1 {
		t.Fatal("old lease released too early", second.refs.Load())
	}
	report.LeaseSurvives = true
	// An old destruction must drain the old lease without retiring epoch 3.
	oldDestroyed := make(chan bool, 1)
	go func() { oldDestroyed <- o.DetachAndWait(2) }()
	select {
	case <-oldDestroyed:
		t.Fatal("old destroy returned during native post")
	default:
	}
	close(second.release)
	oldResult := receive(t, inflight)
	if !errors.Is(oldResult.err, ErrStale) || oldResult.result.Presented || oldResult.result.TransferredPixels != 4 || second.refs.Load() != 0 {
		t.Fatal("old post acknowledged", oldResult)
	}
	report.StalePostNotPublished = true
	if receive(t, oldDestroyed) {
		t.Fatal("old destroy detached current")
	}
	if v, ok := o.Snapshot(); !ok || v.Epoch != 3 {
		t.Fatal("old callback retired new")
	}
	report.OldDestroySafe = true
	if r, err = p.Present(3, f, nil); err != nil || r.TransferredPixels != 48 || !r.Presented {
		t.Fatal(r, err)
	}

	third.entered, third.release = make(chan struct{}), make(chan struct{})
	inflight = submitAsync(p, 3, f, []image.Rectangle{damage})
	receive(t, third.entered)
	destroy := make(chan bool, 1)
	go func() { destroy <- o.DetachAndWait(3) }()
	waitDetached(t, o)
	if _, ok := o.lease(3); ok {
		t.Fatal("new lease during destroy")
	}
	select {
	case <-destroy:
		t.Fatal("destroy returned before post drained")
	default:
	}
	close(third.release)
	oldResult = receive(t, inflight)
	if !errors.Is(oldResult.err, ErrStale) || oldResult.result.Presented || !receive(t, destroy) || third.refs.Load() != 0 {
		t.Fatal("destroy ordering", oldResult)
	}
	report.DestroyDrains = true

	// A destroy of the latest same-window resize must wait not only for
	// its own reference but also for the preceding epoch's blocked lease.
	fourth := fixture()
	fourth.entered, fourth.release = make(chan struct{}), make(chan struct{})
	if !o.Attach(info(4, 8, 6), fourth) {
		t.Fatal("attach fourth")
	}
	inflight = submitAsync(p, 4, f, nil)
	receive(t, fourth.entered)
	fourth.Retain()
	if !o.Attach(info(5, 8, 6), fourth) {
		t.Fatal("resize same native handle")
	}
	destroy = make(chan bool, 1)
	go func() { destroy <- o.DetachAndWait(5) }()
	waitDetached(t, o)
	select {
	case <-destroy:
		t.Fatal("destroy didn't drain preceding resize")
	default:
	}
	close(fourth.release)
	if got := receive(t, inflight); !errors.Is(got.err, ErrStale) || got.result.Presented {
		t.Fatal(got)
	}
	if !receive(t, destroy) || fourth.refs.Load() != 0 {
		t.Fatal("resize lease leaked")
	}
	report.PreviousResizeDrains = true

	o.Close()
	later := fixture()
	if o.Attach(info(6, 8, 6), later) || later.refs.Load() != 0 {
		t.Fatal("closed owner ref")
	}
	report.ClosedRejects = true
	if dir := os.Getenv("VOA_ANDROID_SURFACE_REPORT"); dir != "" {
		data, e := json.MarshalIndent(report, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "android-surface.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", report)
}

func TestAndroidCloseDrainsConcurrentPost(t *testing.T) {
	o := &Owner{}
	w := fixture()
	w.entered, w.release = make(chan struct{}), make(chan struct{})
	o.Attach(info(1, 10, 10), w)
	p := NewPresenter(o)
	f := ownraster.New(10, 10)
	inflight := submitAsync(p, 1, f, nil)
	receive(t, w.entered)
	done := make(chan struct{})
	go func() { o.Close(); close(done) }()
	waitDetached(t, o)
	select {
	case <-done:
		t.Fatal("close returned early")
	default:
	}
	close(w.release)
	if out := receive(t, inflight); !errors.Is(out.err, ErrStale) {
		t.Fatal(out)
	}
	receive(t, done)
	if w.refs.Load() != 0 {
		t.Fatal("close leaked ref")
	}
	o.Close()
}
