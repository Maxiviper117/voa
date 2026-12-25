//go:build linux && nativewayland

package wayland

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func fill(w, h int, v uint32) []uint32 {
	p := make([]uint32, w*h)
	for i := range p {
		p[i] = v
	}
	return p
}
func edit(p []uint32, w int, r image.Rectangle, v uint32) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p[y*w+x] = v
		}
	}
}
func exact(t *testing.T, h *Host, p []uint32, w, height int) {
	t.Helper()
	out := make([]uint32, len(p))
	if err := h.Read(out, w, height); err != nil || !slices.Equal(p, out) {
		t.Fatalf("buffer differs: %v", err)
	}
}

type bufferReport struct {
	Initial, FirstSlot, SecondSlot, ThirdSlot, Deferred, Catchup, Resize, Fractional int
	Commits, Releases                                                                uint64
	MaxBusy                                                                          int
	PreconfigureRejected, Exact, Wake, Suspension, NoBusyOverwrite                   bool
}

func TestWaylandBufferContract(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := openFixture(80, 60)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	report := bufferReport{}
	p := fill(80, 60, 0xff000001)
	all := []image.Rectangle{image.Rect(0, 0, 80, 60)}
	submit := func(p []uint32, w, height int, damage []image.Rectangle, want int, committed bool) int {
		t.Helper()
		n, ok, err := h.Submit(p, w, height, damage)
		if err != nil || ok != committed || n != want {
			t.Fatalf("submit %d %v %v want %d %v", n, ok, err, want, committed)
		}
		if ok {
			exact(t, h, p, w, height)
		}
		return n
	}
	submit(p, 80, 60, all, 0, false)
	report.PreconfigureRejected = true
	if !h.configure(1, 80, 60, false) || h.acked() != 1 {
		t.Fatal("configure not acknowledged")
	}
	report.Initial = submit(p, 80, 60, all, 4800, true)
	a := h.lastSlot()
	frozenA := slices.Clone(p)
	r1 := image.Rect(2, 3, 7, 8)
	edit(p, 80, r1, 0xff010202)
	report.FirstSlot = submit(p, 80, 60, []image.Rectangle{r1}, 4800, true)
	b := h.lastSlot()
	frozenB := slices.Clone(p)
	r2 := image.Rect(7, 8, 12, 13)
	edit(p, 80, r2, 0xff131313)
	report.SecondSlot = submit(p, 80, 60, []image.Rectangle{r2}, 4800, true)
	c := h.lastSlot()
	frozenC := slices.Clone(p)
	if a == b || b == c || a == c || h.busy() != 3 {
		t.Fatal("did not acquire three independently pinned slots")
	}
	report.MaxBusy = h.busy()
	prior := slices.Clone(p)
	r3 := image.Rect(12, 13, 17, 18)
	edit(p, 80, r3, 0xff777777)
	report.Deferred = submit(p, 80, 60, []image.Rectangle{r3}, 0, false)
	exact(t, h, prior, 80, 60)
	for i, want := range map[int][]uint32{a: frozenA, b: frozenB, c: frozenC} {
		got := make([]uint32, len(want))
		if !h.readSlot(i, got, 80, 60) || !slices.Equal(got, want) {
			t.Fatal("in-flight buffer mutated", i)
		}
	}
	report.NoBusyOverwrite = true
	if !h.release(b) || h.release(b) {
		t.Fatal("release is not one-shot")
	}
	// Slot B has missed r2; merge with the latest r3 into a 10x10
	// dirty bounding rectangle rather than copy all 4800 pixels.
	report.Catchup = submit(p, 80, 60, []image.Rectangle{r3}, 100, true)
	if h.lastSlot() != b || h.busy() != 3 {
		t.Fatal("wrong slot reused")
	}
	if !h.release(a) {
		t.Fatal("release A")
	}
	// Slot A missed r1,r2,r3; a new adjacent edit extends its catchup.
	r4 := image.Rect(17, 18, 22, 23)
	edit(p, 80, r4, 0xff198219)
	report.ThirdSlot = submit(p, 80, 60, []image.Rectangle{r4}, 400, true)
	if h.lastSlot() != a {
		t.Fatal("wrong slot A")
	}
	if !h.configure(2, 100, 70, false) || h.acked() != 2 {
		t.Fatal("resize configure")
	}
	p2 := fill(100, 70, 0xff321abc)
	submit(p2, 100, 70, []image.Rectangle{image.Rect(0, 0, 100, 70)}, 0, false)
	if !h.release(c) {
		t.Fatal("release C")
	}
	report.Resize = submit(p2, 100, 70, []image.Rectangle{image.Rect(0, 0, 100, 70)}, 7000, true)
	if !h.scale(150) {
		t.Fatal("fractional scale")
	}
	m, ok := h.Metrics()
	if !ok || m.LogicalWidth != 100 || m.LogicalHeight != 70 || m.Width != 125 || m.Height != 88 || m.Scale120 != 150 {
		t.Fatal(m, ok)
	}
	if !h.release(a) {
		t.Fatal("release old extent")
	}
	p3 := fill(125, 88, 0xffabcdef)
	report.Fractional = submit(p3, 125, 88, []image.Rectangle{image.Rect(0, 0, 125, 88)}, 11000, true)
	if !h.configure(3, 0, 0, true) {
		t.Fatal("suspend")
	}
	if !h.release(b) {
		t.Fatal("release B")
	}
	submit(p3, 125, 88, []image.Rectangle{image.Rect(0, 0, 125, 88)}, 0, false)
	if !h.configure(4, 0, 0, false) {
		t.Fatal("restore")
	}
	report.Suspension = true
	done := make(chan bool, 1)
	go func() { done <- h.Wake() }()
	if !<-done || h.Pump(50) != nil || !h.TakeWake() || h.TakeWake() {
		t.Fatal("wake did not coalesce")
	}
	report.Wake = true
	report.Exact = true
	stats := h.Stats()
	report.Commits = stats.Commits
	report.Releases = stats.Releases
	if stats.Commits != 7 || stats.Releases != 5 {
		t.Fatal(stats)
	}
	if dir := os.Getenv("VOA_WAYLAND_REPORT"); dir != "" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "wayland.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%+v", report)
}

func TestWaylandDesktop(t *testing.T) {
	if os.Getenv("VOA_WAYLAND_DESKTOP") != "1" {
		t.Skip("requires an actual Wayland compositor")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := Open("Voa native Wayland acceptance", 320, 240)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	m, ok := h.Metrics()
	if !ok {
		t.Fatal("missing configure")
	}
	p := fill(m.Width, m.Height, 0xff243869)
	all := []image.Rectangle{image.Rect(0, 0, m.Width, m.Height)}
	for i := 0; i < 12; i++ {
		p[i] = 0xff000000 | uint32(i*10000)
		deadline := time.Now().Add(3 * time.Second)
		for {
			_, ok, err := h.Submit(p, m.Width, m.Height, all)
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				exact(t, h, p, m.Width, m.Height)
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("compositor never released a buffer")
			}
			if err = h.Pump(20); err != nil {
				t.Fatal(err)
			}
		}
		if err = h.Pump(10); err != nil {
			t.Fatal(err)
		}
	}
	if st := h.Stats(); st.Commits != 12 || st.Releases < 9 || st.Busy > 3 {
		t.Fatal(st)
	}
	t.Logf("real compositor buffer commits/releases: %+v", h.Stats())
}
