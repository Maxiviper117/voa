//go:build !android && (linux || (windows && amd64))

package platform

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
)

// A synchronous memory target is a deterministic oracle for the presenter
// contract. It is never selected by production code and is not an X11 test.
type memoryCPUSurface struct {
	frame         *ownraster.Surface
	width, height int
	fail          bool
	closed        bool
	submits       int
}

func (p *memoryCPUSurface) name() string           { return "test-memory" }
func (p *memoryCPUSurface) size() (int, int, bool) { return p.width, p.height, !p.closed }
func (p *memoryCPUSurface) submit(s *ownraster.Surface, dirty []image.Rectangle) error {
	if p.closed || s.W != p.width || s.H != p.height {
		return fmt.Errorf("stale size or closed")
	}
	if p.frame == nil || p.frame.W != s.W || p.frame.H != s.H {
		p.frame = ownraster.New(s.W, s.H)
	}
	p.submits++
	for _, r := range dirty {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			lo, hi := y*s.W+r.Min.X, y*s.W+r.Max.X
			copy(p.frame.Pixels[lo:hi], s.Pixels[lo:hi])
		}
		if p.fail {
			return renderError{fmt.Errorf("injected partial submit failure")}
		}
	}
	return nil
}
func (p *memoryCPUSurface) read(s *ownraster.Surface) error {
	if p.frame == nil || p.frame.W != s.W || p.frame.H != s.H {
		return fmt.Errorf("wrong read size")
	}
	copy(s.Pixels, p.frame.Pixels)
	return nil
}
func (p *memoryCPUSurface) close() { p.closed = true; p.frame = nil }

func TestCPUPresentationInvalidationAndRecovery(t *testing.T) {
	target := &memoryCPUSurface{width: 320, height: 240}
	p := cpuPresentation{target: target}
	s := ownraster.New(320, 240)
	s.Clear(0x123456)
	full := 320 * 240
	demand := func(d []image.Rectangle, want int) {
		t.Helper()
		pixels, err := p.submit(s, d)
		if err != nil || pixels != want {
			t.Fatalf("submit = %d/%v want %d", pixels, err, want)
		}
		if !slices.Equal(s.Pixels, target.frame.Pixels) {
			t.Fatal("target differs")
		}
	}
	demand(nil, full)
	n := target.submits
	demand(nil, 0)
	if n != target.submits {
		t.Fatal("idle submit")
	}
	r := image.Rect(20, 30, 45, 60)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			s.Pixels[y*s.W+x] = 0xff6789ab
		}
	}
	demand([]image.Rectangle{r}, r.Dx()*r.Dy())
	target.frame.Clear(0)
	p.invalidate()
	demand(nil, full)
	target.fail = true
	target.frame.Clear(0)
	p.invalidate()
	if _, err := p.submit(s, nil); err == nil || p.frame.Valid() {
		t.Fatal("failed submit acknowledged")
	}
	target.fail = false
	demand(nil, full)
	target.width, target.height = 400, 300
	s = ownraster.New(400, 300)
	s.Clear(0x090e99)
	demand(nil, 400*300)
	if _, err := p.submit(s, []image.Rectangle{image.Rect(-1, 0, 25, 20)}); err == nil || p.frame.Valid() {
		t.Fatal("invalid damage accepted")
	}
	demand(nil, 400*300)
	target.close()
	if _, err := p.submit(s, []image.Rectangle{r}); err == nil || p.frame.Valid() {
		t.Fatal("closed surface accepted")
	}
}

type presentationReport struct {
	Backend                                        string
	FullBytes, EditBytes, ExposeBytes, ResizeBytes int
	Exact, Idle, NoSDLResources                    bool
}

func assertCapture(t *testing.T, path string, s *ownraster.Surface) {
	t.Helper()
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	im, e := png.Decode(f)
	if e != nil {
		t.Fatal(e)
	}
	if im.Bounds().Dx() != s.W || im.Bounds().Dy() != s.H {
		t.Fatal("capture dimensions")
	}
	for y := 0; y < s.H; y++ {
		for x := 0; x < s.W; x++ {
			r, g, b, _ := im.At(x, y).RGBA()
			p := s.Pixels[y*s.W+x]
			if uint32(r>>8)<<16|uint32(g>>8)<<8|uint32(b>>8) != p&0xffffff {
				t.Fatalf("capture mismatch at %d,%d got %02x/%02x/%02x want %08x", x, y, r>>8, g>>8, b>>8, p)
			}
		}
	}
}

func exerciseCPUPresentation(t *testing.T, desktop bool) presentationReport {
	t.Helper()
	t.Setenv("VOA_CPU_PRESENT", "native")
	var mem *memoryCPUSurface
	var w *Window
	var a *AtlasRenderer
	var e error
	if desktop {
		w, a, e = OpenRenderer("Voa CPU presentation acceptance", 400, 300, CPU)
	} else {
		t.Setenv("SDL_VIDEODRIVER", "dummy")
		mem = &memoryCPUSurface{width: 400, height: 300}
		w, a, e = openCPUContractRenderer("Voa CPU presentation contract", 400, 300, mem)
	}
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	report := presentationReport{Backend: w.cpuPresent.target.name(), NoSDLResources: !legacyTestRenderResources(w, a)}
	if !report.NoSDLResources {
		t.Fatal("native path allocated SDL renderer or textures")
	}
	label := scene.Text("First", "text-lg text-zinc-950")
	label.Absolute = &Rect{X: 20, Y: 25, W: 150, H: 32}
	root := scene.Box("bg-white", label)
	dir := t.TempDir()
	shot := filepath.Join(dir, "frame.png")
	frame := func(layout bool, capture string) AtlasStats {
		t.Helper()
		st, e := a.Frame(root, layout, capture)
		if e != nil {
			t.Fatal(e)
		}
		if capture != "" {
			assertCapture(t, capture, a.own.Canvas().Surface)
		}
		return st
	}
	report.FullBytes = frame(true, shot).PresentationBytes
	// Consume pending native events before measuring incremental edits.
	if _, e := PumpLifecycle(w); e != nil {
		t.Fatal(e)
	}
	_ = frame(false, "")
	report.Idle = frame(false, "").PresentationBytes == 0
	label.Label = "Second"
	report.EditBytes = frame(false, shot).PresentationBytes
	if mem != nil {
		mem.frame.Clear(0)
	}
	if !QueueExpose(w) {
		t.Fatal("queue expose")
	}
	report.ExposeBytes = frame(false, shot).PresentationBytes
	font := a.fontEpoch
	ResizeFixture(w, 480, 360)
	if mem != nil {
		mem.width, mem.height = 480, 360
	}
	if _, e := PumpLifecycle(w); e != nil {
		t.Fatal(e)
	}
	report.ResizeBytes = frame(false, shot).PresentationBytes
	if a.fontEpoch != font {
		t.Fatal("same-scale resize discarded fonts")
	}
	if report.FullBytes != 400*300*4 || report.EditBytes <= 0 || report.EditBytes >= report.FullBytes || report.ExposeBytes != report.FullBytes || report.ResizeBytes != 480*360*4 || !report.Idle {
		t.Fatalf("presentation damage %+v", report)
	}
	if _, e := a.PrepareMotionScene(root); e != nil {
		t.Fatal(e)
	}
	for _, x := range []float64{12, 64, 25} {
		if _, e := a.MotionFrame([]LayerPose{{Node: label, X: x, Scale: 1, Opacity: 1}}, shot); e != nil {
			t.Fatal(e)
		}
		assertCapture(t, shot, a.own.Canvas().Surface)
	}
	report.Exact = true
	return report
}

func TestCPUPresentationContract(t *testing.T) {
	r := exerciseCPUPresentation(t, false)
	if dir := os.Getenv("VOA_CPU_PRESENT_REPORT"); dir != "" {
		data, e := json.Marshal(r)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "surface.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", r)
}

func TestNativeCPUPresentationDesktop(t *testing.T) {
	if os.Getenv("VOA_NATIVE_CPU_DESKTOP") != "1" {
		t.Skip("requires a real X11 or Win32 desktop")
	}
	r := exerciseCPUPresentation(t, true)
	if dir := os.Getenv("VOA_CPU_PRESENT_REPORT"); dir != "" {
		data, e := json.Marshal(r)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "surface.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", r)
}

func TestNativeCPUSelectionFallback(t *testing.T) {
	if !legacySDL {
		t.Skip("legacy SDL fallback intentionally excluded")
	}
	t.Setenv("SDL_VIDEODRIVER", "dummy")
	t.Setenv("VOA_CPU_PRESENT", "auto")
	w, a, e := OpenRenderer("Voa fallback", 400, 300, CPU)
	if e != nil {
		t.Fatal(e)
	}
	if w.cpuPresent != nil || !legacyTestRenderer(w) || !a.OwnCPU() {
		t.Fatal("expected SDL fallback")
	}
	a.Close()
	w.Close()
	t.Setenv("VOA_CPU_PRESENT", "native")
	if w, a, e := OpenRenderer("Voa explicit native", 400, 300, CPU); e == nil {
		a.Close()
		w.Close()
		t.Fatal("explicit native silently fell back")
	}
}

// BenchmarkNativeCPUTransport compares actual platform submission with SDL's
// compatibility path on a graphics host, not GPU rendering or scanout latency.
func BenchmarkNativeCPUTransport(b *testing.B) {
	if os.Getenv("VOA_NATIVE_CPU_DESKTOP") != "1" {
		b.Skip("requires real X11 or Win32 desktop")
	}
	for _, mode := range []string{"sdl", "native"} {
		b.Run(mode, func(b *testing.B) {
			b.Setenv("VOA_CPU_PRESENT", mode)
			w, a, e := OpenRenderer("Voa CPU transport benchmark", 1000, 700, CPU)
			if e != nil {
				b.Fatal(e)
			}
			defer w.Close()
			defer a.Close()
			card := scene.Box("bg-indigo-600")
			card.Absolute = &Rect{X: 24, Y: 24, W: 64, H: 64}
			root := scene.Box("bg-white", card)
			if _, e = a.PrepareMotionScene(root); e != nil {
				b.Fatal(e)
			}
			var bytes int64
			var present time.Duration
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				st, e := a.MotionFrame([]LayerPose{{Node: card, X: float64(i%2) * 64, Scale: 1, Opacity: 1}}, "")
				if e != nil {
					b.Fatal(e)
				}
				bytes += int64(st.PresentationBytes)
				present += st.Present
			}
			b.ReportMetric(float64(bytes)/float64(b.N), "bytes/frame")
			b.ReportMetric(float64(present.Nanoseconds())/float64(b.N), "present-ns/frame")
		})
	}
}

func TestNativeCPUFailureFallback(t *testing.T) {
	if !legacySDL {
		t.Skip("legacy SDL fallback intentionally excluded")
	}
	t.Setenv("SDL_VIDEODRIVER", "dummy")
	t.Setenv("VOA_CPU_PRESENT", "auto")
	target := &memoryCPUSurface{width: 400, height: 300}
	w, a, e := openCPUContractRenderer("Fallback recovery", 400, 300, target)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	root := scene.Box("bg-white", scene.Text("Native fallback", "text-lg"))
	if _, e = a.Frame(root, true, ""); e != nil {
		t.Fatal(e)
	}
	target.fail = true
	QueueExpose(w)
	shot := filepath.Join(t.TempDir(), "fallback.png")
	st, e := a.Frame(root, false, shot)
	if e != nil {
		t.Fatal(e)
	}
	if w.cpuPresent != nil || !legacyTestRenderer(w) || !target.closed || !a.OwnCPU() || st.PresentationBytes != 400*300*4 {
		t.Fatalf("bad recovery: %+v", st)
	}
	assertCapture(t, shot, a.own.Canvas().Surface)
}

func TestNativeCPUSurfaceClose(t *testing.T) {
	t.Setenv("SDL_VIDEODRIVER", "dummy")
	t.Setenv("VOA_CPU_PRESENT", "native")
	target := &memoryCPUSurface{width: 400, height: 300}
	w, a, e := openCPUContractRenderer("Native target close", 400, 300, target)
	if e != nil {
		t.Fatal(e)
	}
	a.Close()
	w.Close()
	if !target.closed {
		t.Fatal("window did not retire presenter")
	}
}

// A rotating slot may copy stale content in addition to current visible damage.
type measuredCPUSurface struct {
	memoryCPUSurface
	actual int
}

func (p *measuredCPUSurface) transferredPixels() int { return p.actual }

func TestCPUPresentationReportsActualSlotTransfer(t *testing.T) {
	target := &measuredCPUSurface{memoryCPUSurface: memoryCPUSurface{width: 40, height: 40}, actual: 1600}
	p := cpuPresentation{target: target}
	s := ownraster.New(40, 40)
	s.Clear(0x102030)
	if n, err := p.submit(s, nil); err != nil || n != 1600 {
		t.Fatal(n, err)
	}
	target.actual = 120
	if n, err := p.submit(s, []image.Rectangle{image.Rect(1, 1, 3, 3)}); err != nil || n != 120 {
		t.Fatalf("reported damage instead of actual catchup: %d %v", n, err)
	}
	target.actual = 1601
	if _, err := p.submit(s, []image.Rectangle{image.Rect(1, 1, 3, 3)}); err == nil || p.frame.Valid() {
		t.Fatal("invalid measurement was accepted")
	}
}
