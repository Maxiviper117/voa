//go:build linux && nativewayland

package wayland

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/scene"
)

type decorReport struct {
	ClientGeometry, Fractional, Pixels, MainIndependent, ReservedBeforeCommit, Backpressure,
	LatestCatchup, Maximize, Fullscreen, ServerSide, Move, Resize, Menu, ReleaseQualified,
	CancelledTouch, NoGesture, NoFallthrough, Close, DoubleClick, TinyGeometry bool
	Reservations, Stages, Commits, Releases, Actions uint64
}

func TestWaylandDecorationContract(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := openFixture(320, 240)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	var report decorReport
	cfg := func(serial uint32, client, max, full, active bool, w, height int) {
		t.Helper()
		if !h.fixtureDecorConfigure(serial, client, max, full, active, w, height) {
			t.Fatal("configure failed")
		}
	}
	draw := func(want bool) {
		t.Helper()
		m, ok := h.Metrics()
		if !ok {
			t.Fatal("no metrics")
		}
		p := fill(m.Width, m.Height, 0xff223344)
		before := h.Stats()
		copied, ok, e := h.Submit(p, m.Width, m.Height, []image.Rectangle{image.Rect(0, 0, m.Width, m.Height)})
		if e != nil || ok != want {
			t.Fatal(copied, ok, e, want)
		}
		if want {
			exact(t, h, p, m.Width, m.Height)
		} else if copied != 0 || h.Stats() != before {
			t.Fatal("deferred changed main ownership")
		}
	}
	releaseAll := func() {
		for part := 0; part < 4; part++ {
			for slot := 0; slot < 3; slot++ {
				h.fixtureDecorRelease(part, slot)
			}
		}
		for slot := 0; slot < 3; slot++ {
			h.release(slot)
		}
	}
	cfg(1, true, false, false, true, 0, 0)
	g := h.fixtureDecorGeometry()
	if g.Window != image.Rect(-6, -34, 326, 246) || g.W != 320 || g.H != 240 || g.Parts[0] != image.Rect(-6, -34, 326, 0) {
		t.Fatal(g)
	}
	report.ClientGeometry = true
	draw(true)
	s := h.fixtureDecorStats()
	if s.Stages != 1 || s.Commits != 1 || s.Busy != 4 || s.Reserved != 0 {
		t.Fatal(s)
	}
	report.ReservedBeforeCommit = true
	// The titlebar has real native rasterized text/controls; app pixels remain exact.
	bg, ok := h.fixtureDecorPixel(0, 2, 20)
	if !ok || bg != 0xfff4f4f5 {
		t.Fatalf("title pixel %08x", bg)
	}
	ink := 0
	for y := 7; y < 28; y++ {
		for x := 12; x < 120; x++ {
			p, ok := h.fixtureDecorPixel(0, x, y)
			if ok && p != bg {
				ink++
			}
		}
	}
	if ink < 20 {
		t.Fatal("title glyphs missing", ink)
	}
	report.Pixels, report.MainIndependent = true, true
	if out := os.Getenv("VOA_WAYLAND_DECOR_CAPTURE"); out != "" {
		g := h.fixtureDecorGeometry()
		img := image.NewRGBA(image.Rect(0, 0, g.Window.Dx(), g.Window.Dy()))
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				if image.Pt(x+g.Window.Min.X, y+g.Window.Min.Y).In(image.Rect(0, 0, g.W, g.H)) {
					img.SetRGBA(x, y, color.RGBA{0x22, 0x33, 0x44, 0xff})
					continue
				}
				for part, r := range g.Parts {
					local := image.Pt(x+g.Window.Min.X, y+g.Window.Min.Y)
					if local.In(r) {
						p, ok := h.fixtureDecorPixel(part, local.X-r.Min.X, local.Y-r.Min.Y)
						if !ok {
							t.Fatal("capture pixel unavailable")
						}
						img.SetRGBA(x, y, color.RGBA{uint8(p >> 16), uint8(p >> 8), uint8(p), 0xff})
						break
					}
				}
			}
		}
		f, e := os.Create(out)
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, img); e != nil {
			f.Close()
			t.Fatal(e)
		}
		if e = f.Close(); e != nil {
			t.Fatal(e)
		}
	}

	// Three independent sets of chrome slots. Leave them busy while releasing only the main slot.
	h.release(h.Stats().Last)
	cfg(2, true, false, false, true, 500, 400)
	draw(true)
	h.release(h.Stats().Last)
	cfg(3, true, false, false, true, 520, 420)
	draw(true)
	h.release(h.Stats().Last)
	before := h.fixtureDecorStats()
	if before.Busy != 12 {
		t.Fatal(before)
	}
	cfg(4, true, false, false, true, 530, 430)
	draw(false)
	if after := h.fixtureDecorStats(); after.Stages != before.Stages || after.Commits != before.Commits || after.Busy != before.Busy {
		t.Fatal(after)
	}
	report.Backpressure = true
	// Superseding configure must use latest geometry, not the deferred size.
	cfg(5, true, false, false, true, 600, 450)
	releaseAll()
	draw(true)
	if g = h.fixtureDecorGeometry(); g.W != 588 || g.H != 410 || g.Window.Dx() != 600 || g.Window.Dy() != 450 {
		t.Fatal(g)
	}
	report.LatestCatchup = true
	releaseAll()
	if !h.scale(150) {
		t.Fatal("fractional scale")
	}
	draw(true)
	m, _ := h.Metrics()
	if m.Width != 735 || m.Height != 513 {
		t.Fatal(m)
	}
	if _, ok := h.fixtureDecorPixel(0, 748, 41); !ok {
		t.Fatal("fractional title framebuffer missing")
	}
	report.Fractional = true
	releaseAll()
	// Hit tests use committed geometry, exact edges, and release-qualified buttons.
	g = h.fixtureDecorGeometry()
	w := float64(g.Parts[0].Dx())
	right := w - 6
	a, edge := h.fixtureDecorHit(0, 1, 1)
	if a != 6 || edge != 5 {
		t.Fatal(a, edge)
	}
	for _, tc := range []struct {
		part int
		x, y float64
		edge int
	}{{1, 2, 20, 4}, {2, 2, 20, 8}, {3, 1, 2, 6}, {3, w - 1, 2, 10}, {3, w / 2, 2, 2}} {
		a, e := h.fixtureDecorHit(tc.part, tc.x, tc.y)
		if a != 6 || e != tc.edge {
			t.Fatal(tc, a, e)
		}
	}
	initial := h.fixtureDecorStats().Actions
	h.fixtureDecorPress(0, 0, 20, 20, 1, false, false)
	if h.fixtureDecorStats().Actions != initial {
		t.Fatal("gesture without serial")
	}
	report.NoGesture = true
	h.fixtureDecorPress(3, 0, 25, 20, 100, false, false)
	if s = h.fixtureDecorStats(); s.LastAction != 1 {
		t.Fatal(s)
	}
	report.Move = true
	h.fixtureDecorPress(4, 1, 2, 20, 110, false, false)
	if s = h.fixtureDecorStats(); s.LastAction != 6 || s.LastEdge != 4 {
		t.Fatal(s)
	}
	report.Resize = true
	h.fixtureDecorPress(5, 0, 25, 20, 120, true, false)
	if s = h.fixtureDecorStats(); s.LastAction != 5 {
		t.Fatal(s)
	}
	report.Menu = true
	h.fixtureDecorPress(6, 0, right-50, 20, 130, false, false)
	now := h.fixtureDecorStats().Actions
	h.fixtureDecorReleasePress(0, 20, 20, false)
	if h.fixtureDecorStats().Actions != now {
		t.Fatal("dragged off button activated")
	}
	h.fixtureDecorPress(7, 0, right-50, 20, 140, false, false)
	h.fixtureDecorReleasePress(0, right-50, 20, false)
	if s = h.fixtureDecorStats(); s.LastAction != 3 || s.Actions != now+1 {
		t.Fatal(s)
	}
	report.ReleaseQualified = true
	h.fixtureDecorPress(8, 0, right-15, 20, 150, false, true)
	h.fixtureDecorCancel(true)
	h.fixtureDecorReleasePress(0, right-15, 20, true)
	if h.Closing() {
		t.Fatal("cancelled touch closed window")
	}
	report.CancelledTouch = true
	h.fixtureDecorPress(9, 0, 40, 20, 1000, false, false)
	h.fixtureDecorPress(10, 0, 40, 20, 1100, false, false)
	if h.fixtureDecorStats().LastAction != 3 {
		t.Fatal("double click maximize")
	}
	report.DoubleClick = true
	if e, ok := h.NextInput(false); ok {
		t.Fatal("decoration fell through to app", e)
	}
	report.NoFallthrough = true

	cfg(6, true, true, false, true, 800, 600)
	draw(true)
	g = h.fixtureDecorGeometry()
	if g.Border != 0 || g.Title != 34 || g.W != 800 || g.H != 566 || g.Window != image.Rect(0, -34, 800, 566) {
		t.Fatal(g)
	}
	report.Maximize = true
	releaseAll()
	cfg(7, true, false, true, true, 800, 600)
	draw(true)
	g = h.fixtureDecorGeometry()
	if g.Title != 0 || g.Border != 0 || g.W != 800 || g.H != 600 || g.Window != image.Rect(0, 0, 800, 600) {
		t.Fatal(g)
	}
	report.Fullscreen = true
	releaseAll()
	cfg(8, false, false, false, true, 640, 480)
	draw(true)
	g = h.fixtureDecorGeometry()
	if g.Client || g.Title != 0 || g.W != 640 || g.H != 480 {
		t.Fatal(g)
	}
	report.ServerSide = true
	releaseAll()
	cfg(9, true, false, false, true, 20, 20)
	draw(true)
	g = h.fixtureDecorGeometry()
	if g.W != 8 || g.H != 1 || g.Title != 34 {
		t.Fatal(g)
	}
	report.TinyGeometry = true
	releaseAll()
	cfg(10, true, false, false, true, 400, 300)
	draw(true)
	g = h.fixtureDecorGeometry()
	right = float64(g.Parts[0].Dx() - 6)
	h.fixtureDecorPress(11, 0, right-15, 17, 2000, false, false)
	if h.Closing() {
		t.Fatal("press prematurely closed")
	}
	h.fixtureDecorReleasePress(0, right-15, 17, false)
	if !h.Closing() {
		t.Fatal("qualified release did not close")
	}
	report.Close = true
	s = h.fixtureDecorStats()
	report.Reservations, report.Stages, report.Commits, report.Releases, report.Actions = s.Reservations, s.Stages, s.Commits, s.Releases, s.Actions
	if out := os.Getenv("VOA_WAYLAND_DECOR_REPORT"); out != "" {
		b, e := json.MarshalIndent(report, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(out, "decor.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", report)
}

func TestWaylandDecorationCapabilities(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, e := openFixture(320, 240)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	if !h.fixtureDecorConfigure(1, true, false, false, true, 0, 0) {
		t.Fatal("configure")
	}
	h.fixtureDecorCaps(4) // minimize only
	m, _ := h.Metrics()
	if _, ok, e := h.Submit(fill(m.Width, m.Height, 0xffeeeeee), m.Width, m.Height, []image.Rectangle{image.Rect(0, 0, m.Width, m.Height)}); e != nil || !ok {
		t.Fatal(ok, e)
	}
	g := h.fixtureDecorGeometry()
	right := float64(g.Parts[0].Dx() - 6)
	if a, _ := h.fixtureDecorHit(0, right-50, 20); a != 4 {
		t.Fatal("minimize not packed next to close", a)
	}
	if a, _ := h.fixtureDecorHit(0, right-85, 20); a != 1 {
		t.Fatal("unsupported maximize still visible", a)
	}
	h.fixtureDecorPress(2, 0, 30, 20, 100, true, false)
	if h.fixtureDecorStats().Actions != 0 {
		t.Fatal("unsupported menu action")
	}
	h.fixtureDecorPress(3, 0, 40, 20, 200, false, false)
	h.fixtureDecorPress(4, 0, 40, 20, 300, false, false)
	if h.fixtureDecorStats().LastAction != 1 {
		t.Fatal("unsupported maximize on double click")
	}
	h.fixtureDecorPress(5, 0, right-50, 20, 400, false, false)
	h.fixtureDecorReleasePress(0, right-50, 20, false)
	if h.fixtureDecorStats().LastAction != 4 {
		t.Fatal("minimize not dispatched")
	}
	h.fixtureDecorPress(6, 0, right-15, 20, 500, false, false)
	if !h.fixtureDecorConfigure(2, true, false, false, true, 420, 340) {
		t.Fatal("configure")
	}
	m, _ = h.Metrics()
	if _, ok, e := h.Submit(fill(m.Width, m.Height, 0xffeeeeee), m.Width, m.Height, []image.Rectangle{image.Rect(0, 0, m.Width, m.Height)}); e != nil || !ok {
		t.Fatal(ok, e)
	}
	right = float64(h.fixtureDecorGeometry().Parts[0].Dx() - 6)
	h.fixtureDecorReleasePress(0, right-15, 20, false)
	if h.Closing() {
		t.Fatal("geometry change retained old pressed action")
	}
}

func TestWaylandDecorationPartialReservation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, e := openFixture(320, 240)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	draw := func(ok bool) {
		t.Helper()
		m, _ := h.Metrics()
		before := h.Stats()
		n, done, err := h.Submit(fill(m.Width, m.Height, 0xffeeeeee), m.Width, m.Height, []image.Rectangle{image.Rect(0, 0, m.Width, m.Height)})
		if err != nil || done != ok {
			t.Fatal(n, done, err)
		}
		if ok {
			h.release(h.Stats().Last)
		} else if n != 0 || h.Stats() != before {
			t.Fatal("partial transfer")
		}
	}
	for i := 1; i <= 3; i++ {
		if !h.fixtureDecorConfigure(uint32(i), true, false, false, true, 320+i, 240+i) {
			t.Fatal("configure")
		}
		draw(true)
	}
	if !h.fixtureDecorRelease(0, 0) {
		t.Fatal("title release")
	}
	if !h.fixtureDecorConfigure(4, true, false, false, true, 340, 260) {
		t.Fatal("configure")
	}
	draw(false)
	if s := h.fixtureDecorStats(); s.Busy != 11 || s.Commits != 3 || s.Stages != 3 {
		t.Fatal("partial title staged", s)
	}
	for i := 1; i < 4; i++ {
		if !h.fixtureDecorRelease(i, 0) {
			t.Fatal("release", i)
		}
	}
	draw(true)
	if s := h.fixtureDecorStats(); s.Busy != 12 || s.Commits != 4 || s.Stages != 4 {
		t.Fatal(s)
	}
}

func TestWaylandDecorationUnchangedParts(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, e := openFixture(320, 240)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	draw := func() {
		t.Helper()
		m, _ := h.Metrics()
		if _, ok, e := h.Submit(fill(m.Width, m.Height, 0xffeeeeee), m.Width, m.Height, []image.Rectangle{image.Rect(0, 0, m.Width, m.Height)}); e != nil || !ok {
			t.Fatal(ok, e)
		}
		h.release(h.Stats().Last)
	}
	if !h.fixtureDecorConfigure(1, true, false, false, true, 0, 0) {
		t.Fatal("configure")
	}
	draw()
	if s := h.fixtureDecorStats(); s.Busy != 4 {
		t.Fatal(s)
	}
	// Only the side strips change height. Titlebar and bottom are reused;
	// bottom's position changes, not its buffer.
	if !h.fixtureDecorConfigure(2, true, false, false, true, 332, 320) {
		t.Fatal("configure")
	}
	draw()
	if s := h.fixtureDecorStats(); s.Busy != 6 {
		t.Fatal("height-only resize repainted title or bottom", s)
	}
	// Width-only resize changes title and bottom. The right edge is moved,
	// but its buffer is kept, so even pinned side strips do not stall.
	if !h.fixtureDecorConfigure(3, true, false, false, true, 400, 320) {
		t.Fatal("configure")
	}
	draw()
	if s := h.fixtureDecorStats(); s.Busy != 8 {
		t.Fatal("width-only resize repainted sides", s)
	}
	// Activation affects only title color.
	if !h.fixtureDecorConfigure(4, true, false, false, false, 400, 320) {
		t.Fatal("configure")
	}
	draw()
	if s := h.fixtureDecorStats(); s.Busy != 9 {
		t.Fatal("activation repainted frame edges", s)
	}
}

// This gate uses actual wl_subsurface objects and real wl_buffer.release
// callbacks. The CPU fixture and headless Vulkan are not a substitute.
func TestWaylandDesktopCSD(t *testing.T) {
	if os.Getenv("VOA_WAYLAND_DESKTOP") != "1" {
		t.Skip("requires actual Wayland compositor")
	}
	t.Setenv("VOA_WAYLAND_DECORATION", "client")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, e := Open("Voa native decoration acceptance", 320, 240)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	if g := h.fixtureDecorGeometry(); !g.Client || g.Fullscreen {
		t.Skip("compositor selected server chrome")
	}
	for i := 0; i < 8; i++ {
		if !h.Resize(320+i*5, 240+i*3) {
			t.Fatal("client size unavailable")
		}
		deadline := time.Now().Add(3 * time.Second)
		for {
			m, ok := h.Metrics()
			if !ok {
				t.Fatal("configure")
			}
			p := fill(m.Width, m.Height, 0xff223344)
			_, done, e := h.Submit(p, m.Width, m.Height, []image.Rectangle{image.Rect(0, 0, m.Width, m.Height)})
			if e != nil {
				t.Fatal(e)
			}
			if done {
				exact(t, h, p, m.Width, m.Height)
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("native chrome or main compositor releases stalled")
			}
			if e = h.Pump(20); e != nil {
				t.Fatal(e)
			}
		}
		if e = h.Pump(15); e != nil {
			t.Fatal(e)
		}
	}
	s := h.fixtureDecorStats()
	if s.Stages < 8 || s.Commits < 8 || s.Releases < 16 || s.Busy > 12 {
		t.Fatal("real synchronized frame lifetimes", s)
	}
	t.Logf("actual compositor decoration lifetimes: %+v", s)
}

// The window geometry starts at negative chrome coordinates while all
// main-surface input, DnD and IME rectangles remain content-local. Fractional
// output scale applies to buffers, never to Wayland input coordinates.
func TestWaylandDecorationContentCoordinateContract(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, e := openFixture(320, 200)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	if !h.scale(150) || !h.fixtureDecorConfigure(1, true, false, false, true, 0, 0) {
		t.Fatal("configure")
	}
	draw := func(want bool) {
		t.Helper()
		m, _ := h.Metrics()
		n, ok, e := h.Submit(fill(m.Width, m.Height, 0xffeeeeee), m.Width, m.Height, []image.Rectangle{image.Rect(0, 0, m.Width, m.Height)})
		if e != nil || ok != want || !want && n != 0 {
			t.Fatal(n, ok, e)
		}
	}
	draw(true)
	if m, _ := h.Metrics(); m.LogicalWidth != 320 || m.LogicalHeight != 200 || m.Width != 400 || m.Height != 250 {
		t.Fatal(m)
	}
	h.fixtureDataEnable()
	zone := scene.DropZone{ID: 1, Revision: 1, Formats: scene.DropText, Bounds: scene.Rect{X: 18, Y: 8, W: 4, H: 4}}
	if !h.DropZones([]scene.DropZone{zone}) {
		t.Fatal("drop zone")
	}
	f := scene.IMEFocus{Session: 1, Generation: 1, Caret: scene.Rect{X: 20, Y: 10, W: 1, H: 15}}
	if !h.IMEFocus(f) {
		t.Fatal("IME focus")
	}
	h.fixtureIME(1)
	if st := h.imeStats(); st.X != 20 || st.Y != 10 || st.Generation != 1 {
		t.Fatal("wrong surface-local caret", st)
	}
	if !h.fixturePointer(6, 1, 1, 20, 10) {
		t.Fatal("pointer")
	}
	if ev, ok := h.NextInput(false); !ok || ev.X != 20 || ev.Y != 10 {
		t.Fatal(ev)
	}
	if h.fixtureDropEnter(scene.DropText, true, 20, 10) != scene.DropText {
		t.Fatal("content drop missed")
	}
	h.fixtureDropLeave()
	if h.fixtureDropEnter(scene.DropText, true, 26, 44) != 0 {
		t.Fatal("window-relative chrome offset incorrectly admitted")
	}
	h.fixtureDropLeave()
	// Fill parent slots; a newer server-side configure cannot publish a
	// new decoration controller before the parent actually commits.
	draw(true)
	draw(true)
	if !h.fixtureDecorConfigure(2, false, false, false, true, 320, 200) {
		t.Fatal("configure")
	}
	draw(false)
	if action, _ := h.fixtureDecorHit(0, 40, 20); action != 1 {
		t.Fatal("deferred frame retired visible titlebar")
	}
	if s := h.imeStats(); s.Generation != 1 || s.X != 20 || s.Y != 10 {
		t.Fatal("deferred native context changed", s)
	}
	if h.fixtureDropEnter(scene.DropText, true, 20, 10) != scene.DropText {
		t.Fatal("deferred native zone changed")
	}
	h.fixtureDropLeave()
	for i := 0; i < 3; i++ {
		h.release(i)
	}
	draw(true)
	if action, _ := h.fixtureDecorHit(0, 40, 20); action != 0 {
		t.Fatal("hidden titlebar remained interactive")
	}
	zone.Revision = 2
	zone.Bounds.X = 40
	if !h.DropZones([]scene.DropZone{zone}) {
		t.Fatal("new drop zone")
	}
	f.Generation = 2
	f.Caret.X = 42
	if !h.IMEFocus(f) {
		t.Fatal("new IME focus")
	}
	if st := h.imeStats(); st.X != 42 || st.Y != 10 || st.Generation != 2 {
		t.Fatal(st)
	}
	if h.fixtureDropEnter(scene.DropText, true, 20, 10) != 0 {
		t.Fatal("old drop zone remained")
	}
	h.fixtureDropLeave()
	if h.fixtureDropEnter(scene.DropText, true, 42, 10) != scene.DropText {
		t.Fatal("new zone missed")
	}
}
