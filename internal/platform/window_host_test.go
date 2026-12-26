//go:build !android && (linux || (windows && amd64))

package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/internal/threadid"
)

type hostReport struct {
	Frames, OrderedEvents, WakeEvents, LiveDepth                               int
	SameThread, PixelExact, WarmGlyphs, NoSDL, Suspended, CloseFirst, SafeStop bool
}

// The deterministic fixture uses the same C FIFO, wake primitive, live-frame
// guard, Go Window, own rasterizer and lifetime rules as the desktop host.
// It does not claim to execute OS window messages or X11 protocol traffic.
func TestWindowHostContract(t *testing.T) {
	runtime.LockOSThread()
	h := newNativeHostFixture(400, 300)
	if h == nil {
		runtime.UnlockOSThread()
		t.Fatal("native host fixture unavailable")
	}
	mem := &memoryCPUSurface{width: 400, height: 300}
	w, a, err := pairNativeHost(h, mem, CPU)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			a.Close()
			w.Close()
		}
	}()
	report := hostReport{NoSDL: !legacyTestResources(w, a), SameThread: true, WarmGlyphs: true, PixelExact: true}
	if !report.NoSDL {
		t.Fatal("allocated SDL resources")
	}
	root := scene.Box("bg-white", scene.Text("Host lifecycle", "text-lg text-zinc-950"))
	shot := filepath.Join(t.TempDir(), "host.png")
	frame := func() {
		t.Helper()
		if _, e := a.Frame(root, true, shot); e != nil {
			t.Fatal(e)
		}
		assertCapture(t, shot, a.own.Canvas().Surface)
	}
	frame()
	epoch := a.fontEpoch
	entries, runs := a.Counts()
	owner := threadid.Current()
	depth := 0
	stop := w.SetLiveFrame(func() {
		depth++
		report.LiveDepth = max(report.LiveDepth, depth)
		report.SameThread = report.SameThread && threadid.Current() == owner
		// Reentrant expose must invalidate without invoking the callback again.
		w.host.expose()
		frame()
		report.Frames++
		depth--
	})
	workerExpose := make(chan bool, 1)
	go func() { workerExpose <- h.expose() }()
	if <-workerExpose || report.Frames != 0 {
		t.Fatal("off-owner exposure entered native host")
	}
	for i := 0; i < 20; i++ {
		x, y := 400+i*3, 300+i*2
		mem.width, mem.height = x, y
		ResizeFixture(w, x, y)
		if !LiveExposeFixture(w) {
			t.Fatal("live expose failed")
		}
		if w.Width != x || w.Height != y || a.fontEpoch != epoch {
			t.Fatal("resize lost metrics or font generation")
		}
		if e, r := a.Counts(); e != entries || r != runs {
			t.Fatal("resize discarded cached text")
		}
	}
	if report.Frames != 20 || report.LiveDepth != 1 || !report.SameThread {
		t.Fatalf("invalid live callback %+v", report)
	}
	h.suspendFixture(true)
	if !w.Suspended() || w.NeedsRedraw() {
		t.Fatal("hidden frame requested")
	}
	if !LiveExposeFixture(w) || report.Frames != 20 {
		t.Fatal("hidden window painted")
	}
	h.suspendFixture(false)
	if w.Suspended() || !w.NeedsRedraw() {
		t.Fatal("restore not invalidated")
	}
	frame()
	report.Suspended = true
	stop()
	if !LiveExposeFixture(w) || report.Frames != 20 {
		t.Fatal("disposed callback invoked")
	}
	frame()
	// Simulate actor backpressure. Pumping lifecycle cannot consume input,
	// and the latest-motion policy must not cross key/press/release barriers.
	events := []ControlInput{{Kind: 7, X: 1}, {Kind: 6, X: 10}, {Kind: 6, X: 20}, {Kind: 5, Key: 9}, {Kind: 6, X: 30}, {Kind: 6, X: 40}, {Kind: 2, X: 40}, {Kind: 4, Text: "abc"}, {Kind: 8}}
	for _, e := range events {
		if !w.queueHost(e) {
			t.Fatal("queue failed")
		}
	}
	for i := 0; i < 10; i++ {
		if q, e := PumpLifecycle(w); q || e != nil {
			t.Fatal(q, e)
		}
	}
	want := []ControlInput{{Kind: 7, X: 1}, {Kind: 6, X: 20}, {Kind: 5, Key: 9}, {Kind: 6, X: 40}, {Kind: 2, X: 40}, {Kind: 4, Text: "abc"}, {Kind: 8}}
	for _, e := range want {
		if got := w.PollLatestControl(0); got != e {
			t.Fatalf("ordered input %+v != %+v", got, e)
		}
		report.OrderedEvents++
	}
	// The FIFO grows and wraps without reordering. Test raw motion separately.
	for i := 0; i < 1000; i++ {
		if !QueueKey(w, i+100) {
			t.Fatal("queue overflow below bound")
		}
	}
	for i := 0; i < 1000; i++ {
		if v := w.PollControl(0); v.Kind != 5 || v.Key != i+100 {
			t.Fatalf("FIFO %d: %+v", i, v)
		}
	}
	wake := w.NewFrameWake()
	done := make(chan struct{})
	go func() {
		time.Sleep(10 * time.Millisecond)
		wake.Notify()
		close(done)
	}()
	start := time.Now()
	if e := w.PollControl(500); e.Kind != 3 || time.Since(start) > 450*time.Millisecond {
		t.Fatal("native wait did not wake", e)
	}
	<-done
	for wake.queued.Load() {
		if e := w.PollControl(100); e.Kind != 3 {
			t.Fatal("wake lost", e)
		}
	}
	// A burst before consumption yields exactly one advisory event.
	for range 1000 {
		wake.Notify()
	}
	for {
		e := w.PollControl(0)
		if e.Kind == 0 {
			break
		}
		if e.Kind != 3 || report.WakeEvents > 0 {
			t.Fatal("excess wake", e)
		}
		report.WakeEvents++
	}
	if report.WakeEvents != 1 || wake.queued.Load() {
		t.Fatal("coalescing failed")
	}

	if !QueueKey(w, 9) || !QueueWindowClose(w) {
		t.Fatal("close fixture failed")
	}
	q, e := PumpLifecycle(w)
	if !q || e != nil || w.PollControl(0).Kind != 1 {
		t.Fatal("close trapped behind input")
	}
	report.CloseFirst = true
	// Late publications may race teardown but can never post through a freed handle.
	workerDone := make(chan struct{})
	go func() {
		for range 1000 {
			wake.Notify()
		}
		close(workerDone)
	}()
	a.Close()
	w.Close()
	closed = true
	w.Close() // teardown must be idempotent
	<-workerDone
	wake.Notify()
	if wake.queued.Load() {
		t.Fatal("post after teardown")
	}
	report.SafeStop = mem.closed
	if !report.SafeStop {
		t.Fatal("surface not released")
	}
	t.Logf("%+v", report)
	if dir := os.Getenv("VOA_HOST_REPORT"); dir != "" {
		data, e := json.Marshal(report)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "host.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestNativeHostSelection(t *testing.T) {
	t.Setenv("VOA_WINDOW_HOST", "invalid")
	if _, _, e := OpenRenderer("invalid", 320, 240, CPU); e == nil {
		t.Fatal("accepted invalid host")
	}
	t.Setenv("VOA_WINDOW_HOST", "native")
	if w, a, e := OpenRenderer("native GPU selection", 320, 240, GPU); e == nil {
		if name, _ := w.Backend(); name != "native Vulkan" {
			t.Fatal(name)
		}
		a.Close()
		w.Close()
	}
	t.Setenv("VOA_CPU_PRESENT", "sdl")
	if _, _, e := OpenRenderer("conflict", 320, 240, CPU); e == nil {
		t.Fatal("SDL presenter accepted for native host")
	}
	if runtime.GOOS == "linux" {
		t.Setenv("DISPLAY", "")
		t.Setenv("WAYLAND_DISPLAY", "")
		t.Setenv("WAYLAND_SOCKET", "")
		t.Setenv("XDG_SESSION_TYPE", "")
		t.Setenv("SDL_VIDEODRIVER", "dummy")
		t.Setenv("VOA_CPU_PRESENT", "auto")
		if w, a, e := OpenRenderer("required", 320, 240, CPU); e == nil {
			a.Close()
			w.Close()
			t.Fatal("required host silently fell back")
		}
		t.Setenv("VOA_WINDOW_HOST", "auto")
		w, a, e := OpenRenderer("fallback", 320, 240, CPU)
		if !legacySDL {
			if e == nil {
				a.Close()
				w.Close()
				t.Fatal("native-only build fell back without native host")
			}
			return
		}
		if e != nil {
			t.Fatal(e)
		}
		defer w.Close()
		defer a.Close()
		if w.HostBackend() != "sdl" || !a.OwnCPU() {
			t.Fatal("unsupported native host did not fall back")
		}
	}
}

// This gate intentionally requires an actual OS window and real framebuffer
// readback. No SDL dummy or memory target is eligible.
func TestNativeWindowHostDesktop(t *testing.T) {
	if os.Getenv("VOA_HOST_DESKTOP") != "1" {
		t.Skip("requires real X11 or Win32 desktop")
	}
	if runtime.GOOS == "linux" {
		t.Setenv("VOA_WINDOW_HOST", "x11")
	} else {
		t.Setenv("VOA_WINDOW_HOST", "native")
	}
	t.Setenv("VOA_CPU_PRESENT", "native")
	w, a, e := OpenRenderer("Voa native host acceptance", 400, 300, CPU)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	if w.HostBackend() == "sdl" || legacyTestResources(w, a) {
		t.Fatal("SDL resources allocated")
	}
	root := scene.Box("bg-white", scene.Text("Native Window", "text-lg"))
	shot := filepath.Join(t.TempDir(), "desktop.png")
	draw := func() {
		t.Helper()
		if _, err := a.Frame(root, true, shot); err != nil {
			t.Fatal(err)
		}
		assertCapture(t, shot, a.own.Canvas().Surface)
	}
	for i := 0; i < 10; i++ {
		ww, hh := w.Metrics().NativeSizeForLogical(400+i*5, 300+i*4)
		ResizeFixture(w, ww, hh)
		deadline := time.Now().Add(2 * time.Second)
		for {
			if _, err := PumpLifecycle(w); err != nil {
				t.Fatal(err)
			}
			if err := a.SyncDrawable(); err != nil {
				t.Fatal(err)
			}
			if w.Width == ww && w.Height == hh {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("native WM did not resize to %dx%d: %dx%d", ww, hh, w.Width, w.Height)
			}
			time.Sleep(10 * time.Millisecond)
		}
		draw()
	}
	wake := w.NewFrameWake()
	// Drain normal native events, then wake an actual native message wait.
	for range 100 {
		e := w.PollControl(0)
		if e.Kind == 0 {
			break
		}
	}
	done := make(chan struct{})
	go func() { time.Sleep(20 * time.Millisecond); wake.Notify(); close(done) }()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		w.PollControl(100)
		select {
		case <-done:
			if !wake.queued.Load() {
				goto woke
			}
		default:
		}
	}
	t.Fatal("native desktop wake failed")
woke:
	if !QueueWindowClose(w) {
		t.Fatal("close failed")
	}
	if q, e := PumpLifecycle(w); !q || e != nil {
		t.Fatal(q, e)
	}
	t.Logf("native desktop: %s / %s, exact capture at ten sizes", w.HostBackend(), w.cpuPresent.target.name())
}

func TestWindowHostOverflowFailsClosed(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := newNativeHostFixture(320, 240)
	if h == nil {
		t.Fatal("host fixture")
	}
	defer h.close()
	for i := 0; i < 65536; i++ {
		if !h.inject(ControlInput{Kind: 5, Key: i + 1}) {
			t.Fatalf("early capacity failure %d", i)
		}
	}
	if h.inject(ControlInput{Kind: 5, Key: 65537}) {
		t.Fatal("queue grew beyond hard limit")
	}
	if err := h.pump(); err == nil {
		t.Fatal("overflow was silently ignored")
	}
	if _, err := h.poll(0, false); err == nil {
		t.Fatal("poll obscured queue overflow")
	}
}

func TestWindowHostScaleTransition(t *testing.T) {
	runtime.LockOSThread()
	h := newNativeHostFixture(400, 300)
	if h == nil {
		runtime.UnlockOSThread()
		t.Fatal("native fixture")
	}
	mem := &memoryCPUSurface{width: 400, height: 300}
	w, a, e := pairNativeHost(h, mem, CPU)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	root := scene.Box("bg-white", scene.Text("DPI host", "text-lg"))
	frame := func() {
		t.Helper()
		shot := filepath.Join(t.TempDir(), "dpi.png")
		if _, e := a.Frame(root, true, shot); e != nil {
			t.Fatal(e)
		}
		assertCapture(t, shot, a.own.Canvas().Surface)
	}
	frame()
	for _, scale := range []float64{1.25, 1.5, 2, 1} {
		epoch := a.fontEpoch
		mem.width, mem.height = int(400*scale), int(300*scale)
		if e := w.SetDisplayScaleFixture(scale); e != nil {
			t.Fatal(e)
		}
		frame()
		lw, lh := w.Metrics().LogicalSize()
		if lw != 400 || lh != 300 || w.Width != mem.width || w.Height != mem.height || a.fontEpoch == epoch {
			t.Fatalf("invalid DPI transition: %+v", w.Metrics())
		}
		w.UseLogicalInput()
		if got, e := w.InjectControl(ControlInput{Kind: 2, X: 80, Y: 40}); e != nil || got.X != 80 || got.Y != 40 {
			t.Fatal(got, e)
		}
	}
}
