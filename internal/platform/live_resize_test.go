//go:build !android && (linux || (windows && amd64))

package platform

import (
	"os"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/internal/threadid"
)

func TestLiveExposeSameThreadAndRetainedGlyphs(t *testing.T) {
	if os.Getenv("SDL_VIDEODRIVER") == "" {
		t.Setenv("SDL_VIDEODRIVER", "dummy")
	}
	w, a, e := openDefaultTestRenderer(t, "live resize", 400, 300, CPU)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	root := scene.Box("bg-white", scene.Text("Live resize", "text-lg text-zinc-950"))
	if _, e = a.Frame(root, true, ""); e != nil {
		t.Fatal(e)
	}
	epoch := a.fontEpoch
	entries, runs := a.Counts()
	if entries == 0 || runs == 0 {
		t.Fatal("fixture did not warm fonts")
	}
	owner := threadid.Current()
	calls := 0
	stop := w.SetLiveFrame(func() {
		calls++
		if threadid.Current() != owner {
			t.Error("callback moved threads")
		}
		if calls == 1 {
			// Posting another expose inside the callback must not recurse.
			QueueExpose(w)
		}
		if _, err := a.Frame(root, true, ""); err != nil {
			t.Error(err)
		}
	})
	defer stop()
	// An unarmed event (including an event posted from a worker) only
	// sets redraw. It must never execute the render callback.
	done := make(chan bool, 1)
	if w.host != nil {
		// Native expose is owner-only. Workers notify via FrameWake; an
		// attempted direct expose must be rejected rather than racing the owner.
		wake := w.NewFrameWake()
		go func() {
			rejected := !QueueExpose(w)
			wake.Notify()
			done <- rejected
		}()
	} else {
		go func() { done <- QueueExpose(w) }()
	}
	if !<-done || calls != 0 {
		t.Fatal("worker executed render callback")
	}
	for i, size := range [][2]int{{420, 310}, {460, 350}, {500, 370}, {420, 300}, {400, 300}} {
		ResizeFixture(w, size[0], size[1])
		if !LiveExposeFixture(w) {
			t.Fatal("could not post expose")
		}
		// No event polling here: the expose must have completed a real
		// framebuffer update on the callback stack before return.
		if calls != i+1 {
			t.Fatalf("expected synchronous expose %d, calls=%d", i+1, calls)
		}
		if w.Width != size[0] || w.Height != size[1] || root.Bounds.W != float64(size[0]) || root.Bounds.H != float64(size[1]) {
			t.Fatalf("stale drawable %dx%d / %+v", w.Width, w.Height, root.Bounds)
		}
		if a.own.Canvas().Surface.W != w.Width || a.own.Canvas().Surface.H != w.Height {
			t.Fatal("stale retained raster")
		}
		if a.fontEpoch != epoch {
			t.Fatal("same-scale resize discarded glyph generation")
		}
		if gotEntries, gotRuns := a.Counts(); gotEntries != entries || gotRuns != runs {
			t.Fatal("resize discarded warmed cache")
		}
	}
	stop()
	if !LiveExposeFixture(w) || calls != 5 {
		t.Fatal("disposed callback was called")
	}
}
