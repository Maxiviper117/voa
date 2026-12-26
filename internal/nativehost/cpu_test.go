package nativehost

import (
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/display"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
	"image"
	"testing"
)

type drawableFixture struct {
	state      CPUState
	stale      bool
	calls      int
	last       uint64
	lastPixels uint32
}

func (d *drawableFixture) SyncCPU() CPUState { return d.state }
func (d *drawableFixture) SubmitCPU(epoch uint64, s *ownraster.Surface, dirty []image.Rectangle) (int, bool, error) {
	d.calls++
	if d.stale {
		d.stale = false
		d.state.Epoch++
		d.state.Redraw = true
		return 0, false, nil
	}
	if !d.state.Available || epoch != d.state.Epoch {
		return 0, false, nil
	}
	d.state.Redraw = false
	d.last = epoch
	d.lastPixels = s.Pixels[0]
	pixels := 0
	for _, r := range dirty {
		pixels += r.Dx() * r.Dy()
	}
	return pixels, true, nil
}

type shapeOnlyFonts struct{}

func (shapeOnlyFonts) Shape(s style.Style, _ string) (rendergeo.TextRun, error) {
	return rendergeo.TextRun{Width: s.Size, Height: s.Size, BaselineOffset: s.Size * .25, CaretX: func(i int) float64 { return s.Size * .5 * float64(i) }, Masks: func(float64, float64, func(*rendergeo.MaskEntry, float64, float64) error) error { return nil }}, nil
}
func (shapeOnlyFonts) Icon(string, int) (*rendergeo.MaskEntry, error) { return nil, nil }

func TestCPUPainterEpochAndExposure(t *testing.T) {
	target := &drawableFixture{}
	p, e := NewCPUPainter(target, shapeOnlyFonts{})
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	r := scene.Box("bg-white")
	if st, e := p.PrepareMotionScene(r); e != nil || !st.Deferred {
		t.Fatal(st, e)
	}
	if st, e := p.MotionFrame(nil, ""); e != nil || !st.Deferred || target.calls != 0 {
		t.Fatal("unattached surface posted", st, e)
	}
	target.state = CPUState{Metrics: display.NewMetrics(40, 30, 40, 30, 1), Epoch: 1, Available: true, Redraw: true}
	target.stale = true
	if st, e := p.MotionFrame(nil, ""); e != nil || !st.Deferred || target.last != 0 {
		t.Fatal("stale surface was acknowledged", st, e)
	}
	if st, e := p.MotionFrame(nil, ""); e != nil || st.Deferred || st.DirtyPixels != 1200 || target.last != 2 {
		t.Fatal("same-size replacement lost full transfer", st, e)
	}
	calls := target.calls
	if st, e := p.MotionFrame(nil, ""); e != nil || st.Deferred || target.calls != calls {
		t.Fatal("idle transfer", st, e)
	}
	target.state.Redraw = true
	if st, e := p.MotionFrame(nil, ""); e != nil || st.DirtyPixels != 1200 || target.calls != calls+1 {
		t.Fatal("native exposure ignored", st, e)
	}
	target.state.Available = false
	newRoot := scene.Box("bg-indigo-600")
	if st, e := p.PrepareMotionScene(newRoot); e != nil || !st.Deferred {
		t.Fatal(st, e)
	}
	if st, e := p.MotionFrame(nil, ""); e != nil || !st.Deferred {
		t.Fatal(st, e)
	}
	target.state = CPUState{Metrics: display.NewMetrics(80, 60, 80, 60, 2), Epoch: 3, Available: true, Redraw: true}
	if st, e := p.MotionFrame(nil, ""); e != nil || st.Deferred || st.DirtyPixels != 4800 || target.last != 3 || target.lastPixels&0xffffff != 0x4f46e5 || newRoot.Bounds.W != 80 {
		t.Fatal("latest scene lost across surface change", st, e, newRoot.Bounds)
	}
	if e = p.RecreateDrawable(15, 12); e != nil || target.state.Metrics.PixelWidth != 80 || target.state.Metrics.PixelHeight != 60 {
		t.Fatal("stale scene resized native surface", e)
	}
	target.state.Epoch = 2
	if _, e = p.MotionFrame(nil, ""); e == nil {
		t.Fatal("regressed epoch accepted")
	}
}

func TestCPUPainterCandidateUsesPhysicalScale(t *testing.T) {
	target := &drawableFixture{state: CPUState{Metrics: display.NewMetrics(200, 160, 200, 160, 2), Epoch: 1, Available: true, Redraw: true}}
	p, e := NewCPUPainter(target, shapeOnlyFonts{})
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	n := scene.MakeNode("input", "ABC", "px-2 text-lg h-10")
	n.Caret = 1
	if _, e = p.PrepareMotionScene(n); e != nil {
		t.Fatal(e)
	}
	if _, e = p.MotionFrame(nil, ""); e != nil {
		t.Fatal(e)
	}
	f := target.state.Metrics.Scale
	expected := rendergeo.CandidateRect(n.Bounds, rendergeo.ScaleStyle(n.Style, f), f, n.Style.Size*f*.5)
	if got := p.IMECaret(n); got != expected {
		t.Fatal(got, expected)
	}
}
