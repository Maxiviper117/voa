package android

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/androidhost"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/style"
	"github.com/Maxiviper117/voa/ui"
)

// Controlled memory target for the real Android host/CPU painter. No
// Android-runtime or native-font execution is implied by this fixture.
type drawable struct {
	refs  atomic.Int32
	pixel atomic.Uint32
}

func (d *drawable) Retain()  { d.refs.Add(1) }
func (d *drawable) Release() { d.refs.Add(-1) }
func (d *drawable) Submit(s *ownraster.Surface, rects []image.Rectangle) (int, error) {
	if d.refs.Load() < 1 {
		return 0, errors.New("retired drawable")
	}
	var sum uint32 = 2166136261
	for _, px := range s.Pixels {
		sum = (sum ^ px) * 16777619
	}
	d.pixel.Store(sum)
	n := 0
	for _, r := range rects {
		n += r.Dx() * r.Dy()
	}
	return n, nil
}

type noFonts struct{}

func (noFonts) Shape(style.Style, string) (rendergeo.TextRun, error) {
	return rendergeo.TextRun{Width: 16, Height: 12, BaselineOffset: 10, CaretX: func(int) float64 { return 0 }, Masks: func(float64, float64, func(*rendergeo.MaskEntry, float64, float64) error) error { return nil }}, nil
}
func (noFonts) Icon(string, int) (*rendergeo.MaskEntry, error) {
	return nil, errors.New("unexpected icon")
}

func TestRegistrationContract(t *testing.T) {
	var r registry
	var calls atomic.Int32
	need := func(ok bool, why string) {
		t.Helper()
		if !ok {
			t.Fatal(why)
		}
	}
	report := map[string]int{}
	check := func(name string, ok bool) { t.Helper(); need(ok, name); report[name] = 1 }
	check("Missing", r.get() == nil && r.session(60) == nil)
	check("NilRejected", register[int, int](&r, nil) != nil)
	factory := func() app.Program[int, int] {
		calls.Add(1)
		return app.Program[int, int]{
			Initial: 0, Clone: func(m int) int { return m },
			Feature: app.Reduce[int, int, app.None](func(m, msg int) app.Step[int, int, app.None] { return app.Next[int, int, app.None](m + msg) }),
			Controls: func(c *app.Controls[int, int]) *ui.FocusScope {
				value := app.BindControl(c, func(m int) bool { return m != 0 }, func(checked bool) int {
					if checked {
						return 1
					}
					return -1
				})
				switcher := ui.Switch(c.Scope, "Test", value, ui.ControlOptions{})
				return ui.NewFocusScope(ui.Box("bg-white p-2", switcher.Root), switcher)
			},
		}
	}
	check("Registered", register(&r, factory) == nil)
	check("Lazy", calls.Load() == 0)
	check("DuplicateRejected", register(&r, func() app.Program[int, int] { panic("wrong factory") }) != nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	start := func() (*androidhost.Host, *drawable, chan error) {
		t.Helper()
		s := r.session(60)
		need(s != nil && s.begin() && !s.begin(), "one start per session")
		h := s.host
		d := &drawable{}
		d.refs.Store(1)
		need(h.Attach(androidsurface.Info{Epoch: 1, Width: 160, Height: 100, Density: 1}, d), "attach")
		p, e := nativehost.NewCPUPainter(h, noFonts{})
		if e != nil {
			t.Fatal(e)
		}
		ticket, ok := h.Redraw(1)
		need(ok, "redraw ticket")
		done := make(chan error, 1)
		go func() { done <- s.run(ctx, h, p, nil) }()
		t.Cleanup(func() {
			h.Stop()
			select {
			case e := <-done:
				if e != nil {
					t.Error(e)
				}
			case <-time.After(time.Second):
				t.Error("session did not stop")
			}
			if d.refs.Load() != 0 {
				t.Error("drawable not drained")
			}
		})
		need(h.WaitRedraw(ctx, 1, ticket), "first frame receipt")
		return h, d, done
	}
	h1, d1, _ := start()
	startPixel := d1.pixel.Load()
	var initial androidhost.AccessibilityState
	for ctx.Err() == nil {
		initial = h1.AccessibilitySnapshot()
		if len(initial.Nodes) == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	check("FirstFrame", startPixel != 0 && len(initial.Nodes) == 1 && !initial.Nodes[0].Node.Checked)
	need(h1.AccessibilityClick(1, initial.Revision, initial.Nodes[0].ID), "actor action")
	for d1.pixel.Load() == startPixel && ctx.Err() == nil {
		time.Sleep(time.Millisecond)
	}
	var changed androidhost.AccessibilityState
	for ctx.Err() == nil {
		changed = h1.AccessibilitySnapshot()
		if len(changed.Nodes) == 1 && changed.Nodes[0].Node.Checked {
			break
		}
		time.Sleep(time.Millisecond)
	}
	check("FirstChanges", d1.pixel.Load() != startPixel && changed.Revision > initial.Revision && len(changed.Nodes) == 1 && changed.Nodes[0].Node.Checked)
	_, d2, _ := start()
	check("OneStart", true)
	check("FreshSession", calls.Load() == 2 && d2.pixel.Load() == startPixel && d1.pixel.Load() != d2.pixel.Load())
	// Panic is contained before the app takes ownership; a second factory
	// cannot replace the process registration.
	var bad registry
	need(register(&bad, func() app.Program[int, int] { panic("factory") }) == nil, "bad factory")
	h := androidhost.New(60)
	d := &drawable{}
	d.refs.Store(1)
	need(h.Attach(androidsurface.Info{Epoch: 1, Width: 160, Height: 100, Density: 1}, d), "bad attach")
	p, e := nativehost.NewCPUPainter(h, noFonts{})
	if e != nil {
		t.Fatal(e)
	}
	check("FactoryFailure", bad.get()(ctx, h, p, nil) != nil && d.refs.Load() == 0)
	if dir := os.Getenv("VOA_ANDROID_REGISTER_REPORT"); dir != "" {
		b, _ := json.Marshal(report)
		if err := os.WriteFile(filepath.Join(dir, "registration.json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
