package android

import (
	"context"
	"errors"
	"strings"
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

type mixedFonts struct{ noFonts }

func (mixedFonts) Shape(s style.Style, text string) (rendergeo.TextRun, error) {
	if s.FontFamily == "app:fixture" && s.FontVariations != "" && strings.Contains(text, "日本語") {
		return rendergeo.TextRun{}, errors.New("native face does not have the requested axes")
	}
	alpha := byte(100)
	width := 40.0
	if strings.Contains(text, "日本語") {
		alpha = 255
		width = 100
	}
	entry := &rendergeo.MaskEntry{Mask: ownraster.NewMask(2, 2, []byte{alpha, alpha, alpha, alpha}), Glyph: true, PPEM: 16}
	return rendergeo.TextRun{Width: width, Height: 16, BaselineOffset: 12, CaretX: func(int) float64 { return 0 }, Masks: func(x, y float64, emit func(*rendergeo.MaskEntry, float64, float64) error) error {
		return emit(entry, x, y-10)
	}}, nil
}

// Real actor+presenter with a deliberately strict controlled font provider.
// This checks error propagation, not Android's real system fallback.
func TestBundledFontMixedScriptHost(t *testing.T) {
	for _, strict := range []bool{false, true} {
		t.Run(map[bool]string{true: "strict", false: "generic"}[strict], func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var committed atomic.Bool
			p := app.Program[bool, bool]{Initial: false, Clone: func(m bool) bool { return m }, Feature: app.Reduce[bool, bool, app.None](func(m, msg bool) app.Step[bool, bool, app.None] {
				committed.Store(msg)
				return app.Next[bool, bool, app.None](msg)
			}),
				Controls: func(c *app.Controls[bool, bool]) *ui.FocusScope {
					value := app.BindControl(c, func(m bool) string {
						if m {
							return "ação 日本語 العربية 😀"
						}
						return "ação"
					}, func(string) bool { return false })
					label := c.Scope.LiveText(value, "text-lg text-slate-900")
					if strict {
						label.Style.FontFamily = "app:fixture"
						label.Style.FontVariations = "wght=550"
					}
					b := ui.ActionButton(c.Scope, "Mixed script", func() { c.Send(true) }, ui.ControlOptions{})
					return ui.NewFocusScope(ui.Box("bg-white p-4", label, b.Root), b)
				}}
			h := androidhost.New(60)
			d := &drawable{}
			d.refs.Store(1)
			if !h.Attach(androidsurface.Info{Epoch: 1, Width: 160, Height: 100, Density: 1}, d) {
				t.Fatal("attach")
			}
			painter, e := nativehost.NewCPUPainter(h, mixedFonts{})
			if e != nil {
				t.Fatal(e)
			}
			ticket, ok := h.Redraw(1)
			if !ok {
				t.Fatal("redraw")
			}
			done := make(chan error, 1)
			go func() { done <- app.RunHosted(ctx, p, h, painter) }()
			defer h.Stop()
			if !h.WaitRedraw(ctx, 1, ticket) {
				t.Fatal("initial frame")
			}
			first := d.pixel.Load()
			var state androidhost.AccessibilityState
			for ctx.Err() == nil {
				state = h.AccessibilitySnapshot()
				if len(state.Nodes) == 1 {
					break
				}
				time.Sleep(time.Millisecond)
			}
			if len(state.Nodes) != 1 || !h.AccessibilityClick(1, state.Revision, state.Nodes[0].ID) {
				t.Fatal("click")
			}
			if strict {
				select {
				case e := <-done:
					if e == nil || !strings.Contains(e.Error(), "requested axes") {
						t.Fatal(e)
					}
				case <-ctx.Done():
					t.Fatal("strict failure was not propagated")
				}
				if !committed.Load() || d.pixel.Load() != first || d.refs.Load() != 0 {
					t.Fatal("strict error changed presented frame or leaked surface")
				}
			} else {
				for d.pixel.Load() == first && ctx.Err() == nil {
					time.Sleep(time.Millisecond)
				}
				if !committed.Load() || d.pixel.Load() == first {
					t.Fatalf("generic did not present; committed=%v frame=%x prior=%x", committed.Load(), d.pixel.Load(), first)
				}
				h.Stop()
				select {
				case e := <-done:
					if e != nil {
						t.Fatal(e)
					}
				case <-ctx.Done():
					t.Fatal("stop")
				}
			}
		})
	}
}
