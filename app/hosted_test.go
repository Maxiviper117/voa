package app

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/display"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

type wakeFixture chan struct{}

func (w wakeFixture) Notify() {
	select {
	case w <- struct{}{}:
	default:
	}
}

// The test host is deliberately a memory surface. The actual production
// app.Program and CPUPainter run unmodified, and all framebuffer/scene
// state is on the host owner. Only Wake.Notify crosses threads.
type hostedFixture struct {
	state                   nativehost.CPUState
	wake                    wakeFixture
	attempts, posts, events int
	deferred                int
	admissions              []int
	frame                   []uint32
	first, last             []uint32
	closed, logical         bool
	err                     error
}

func newHostedFixture() *hostedFixture {
	return &hostedFixture{state: nativehost.CPUState{Metrics: display.NewMetrics(320, 240, 320, 240, 1), Epoch: 1, Available: true, Redraw: true}, wake: make(wakeFixture, 1)}
}
func (w *hostedFixture) Close()                        { w.closed = true }
func (w *hostedFixture) UseLogicalInput()              { w.logical = true }
func (w *hostedFixture) Metrics() display.Metrics      { return w.state.Metrics }
func (w *hostedFixture) PollDisplayMetrics()           {}
func (w *hostedFixture) RefreshRate() int              { return 120 }
func (w *hostedFixture) Suspended() bool               { return !w.state.Available }
func (w *hostedFixture) NeedsRedraw() bool             { return w.state.Available && w.state.Redraw }
func (w *hostedFixture) WakeNotifier() nativehost.Wake { return w.wake }
func (w *hostedFixture) SetLiveFrame(func()) func()    { return func() {} }
func (w *hostedFixture) PumpLifecycle() (bool, error)  { return w.posts >= 3 && w.events >= 2, w.err }
func (w *hostedFixture) PollControl(timeout int) scene.ControlInput {
	return w.PollLatestControl(timeout)
}
func (w *hostedFixture) PollLatestControl(timeout int) scene.ControlInput {
	if w.state.Redraw || w.posts < w.events+1 {
		w.err = fmt.Errorf("input before exact presentation")
		return scene.ControlInput{Kind: 1}
	}
	if w.events < 2 {
		w.admissions = append(w.admissions, w.posts)
		w.events++
		return scene.ControlInput{Kind: 2, X: 24, Y: 24}
	}
	if w.posts >= 3 {
		return scene.ControlInput{Kind: 1}
	}
	select {
	case <-w.wake:
	case <-time.After(time.Duration(timeout) * time.Millisecond):
	}
	return scene.ControlInput{}
}
func (w *hostedFixture) EventError() error                 { return w.err }
func (w *hostedFixture) ResumeIMEInput()                   {}
func (w *hostedFixture) SetIMEFocus(f scene.IMEFocus) bool { return f.Generation == 0 }
func (w *hostedFixture) SetDropZones(z []scene.DropZone) error {
	if len(z) != 0 {
		return fmt.Errorf("unsupported drop fixture")
	}
	return nil
}
func (w *hostedFixture) CompleteDrop(uint64, bool)               {}
func (w *hostedFixture) RequestClipboard(scene.ClipboardRequest) {}
func (w *hostedFixture) SyncCPU() nativehost.CPUState            { return w.state }
func (w *hostedFixture) SubmitCPU(epoch uint64, s *ownraster.Surface, damage []image.Rectangle) (int, bool, error) {
	w.attempts++
	if epoch != w.state.Epoch || !w.state.Available {
		return 0, false, nil
	}
	// Simulate a rejected initial native post, then a rejected actor-changed
	// frame. The next retry must transfer a complete surface, not the empty
	// damage from a frame already rasterized but never presented.
	if w.attempts == 1 || w.attempts == 3 {
		w.deferred++
		w.state.Redraw = true
		return 0, false, nil
	}
	full := image.Rect(0, 0, s.W, s.H)
	if w.state.Redraw && (len(damage) != 1 || damage[0] != full) {
		return 0, false, fmt.Errorf("lost deferred frame damage")
	}
	if len(w.frame) != len(s.Pixels) {
		w.frame = make([]uint32, len(s.Pixels))
	}
	pixels := 0
	for _, r := range damage {
		if !r.In(full) {
			return 0, false, fmt.Errorf("bad transfer damage")
		}
		pixels += r.Dx() * r.Dy()
		for y := r.Min.Y; y < r.Max.Y; y++ {
			lo, hi := y*s.W+r.Min.X, y*s.W+r.Max.X
			copy(w.frame[lo:hi], s.Pixels[lo:hi])
		}
	}
	if !slices.Equal(w.frame, s.Pixels) {
		return 0, false, fmt.Errorf("presented pixels differ")
	}
	w.posts++
	w.state.Redraw = false
	if w.posts == 1 {
		w.first = slices.Clone(w.frame)
	}
	w.last = slices.Clone(w.frame)
	return pixels, true, nil
}

var _ nativehost.Window = (*hostedFixture)(nil)
var _ nativehost.CPUDrawable = (*hostedFixture)(nil)

// Deterministic font data for the host contract; not a device font engine.
type hostedFonts struct{ mask *rendergeo.MaskEntry }

func newHostedFonts() hostedFonts {
	return hostedFonts{mask: &rendergeo.MaskEntry{Mask: ownraster.NewMask(4, 6, []byte{
		0, 255, 255, 0, 255, 0, 0, 255, 255, 255, 255, 255, 255, 0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255,
	}), Glyph: true, PPEM: 14}}
}
func (f hostedFonts) Shape(s style.Style, txt string) (rendergeo.TextRun, error) {
	step := s.Size * .55
	n := len([]rune(txt))
	return rendergeo.TextRun{Width: float64(n) * step, Height: s.Size, BaselineOffset: s.Size * .3,
		CaretX: func(i int) float64 { return float64(i) * step },
		Masks: func(x, y float64, emit func(*rendergeo.MaskEntry, float64, float64) error) error {
			for i := 0; i < n; i++ {
				if e := emit(f.mask, x+float64(i)*step, y-6); e != nil {
					return e
				}
			}
			return nil
		}}, nil
}
func (f hostedFonts) Icon(string, int) (*rendergeo.MaskEntry, error) { return f.mask, nil }

func TestHostedProgramNativeReceipt(t *testing.T) {
	p := controlledSave()
	p.History = &History[sample, string]{}
	p.Feature = Reduce[sample, string, None](func(m sample, msg string) transition {
		if msg == "saved" {
			m.Count++
			m.Saving = m.Count >= 2
		}
		return Next[sample, string, None](m)
	})
	w := newHostedFixture()
	painter, e := nativehost.NewCPUPainter(w, newHostedFonts())
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	if e = RunHosted(ctx, p, w, painter); e != nil {
		t.Fatal(e)
	}
	history := p.History.Entries()
	if !w.closed || !w.logical || w.deferred != 2 || w.posts != 3 || !slices.Equal(w.admissions, []int{1, 2}) || len(history) != 2 || history[0].Sequence != 2 || history[1].Sequence != 3 || slices.Equal(w.first, w.last) {
		t.Fatalf("host: closed=%v logical=%v attempts=%d posts=%d deferred=%d admissions=%v history=%+v", w.closed, w.logical, w.attempts, w.posts, w.deferred, w.admissions, history)
	}
	report := map[string]int{"Posts": w.posts, "Deferred": w.deferred, "Controls": len(history), "LastRevision": int(history[1].Sequence), "InputAfterPresent": 1, "Pixels": 1, "Closed": 1}
	if dir := os.Getenv("VOA_HOSTED_PROGRAM_REPORT"); dir != "" {
		b, _ := json.Marshal(report)
		if e = os.WriteFile(filepath.Join(dir, "hosted-program.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", report)
}
