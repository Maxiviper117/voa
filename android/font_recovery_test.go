package android

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/androidfont"
	"github.com/Maxiviper117/voa/internal/platform/androidhost"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
	"github.com/Maxiviper117/voa/style"
	"github.com/Maxiviper117/voa/ui"
)

type recoveryFonts struct {
	strictCalls atomic.Int32
	fatal       bool
}

func (f *recoveryFonts) Shape(r androidfont.Request) (androidfont.Run, error) {
	if r.Variations != "" && strings.Contains(r.Text, "日本語") {
		f.strictCalls.Add(1)
		if f.fatal {
			return androidfont.Run{}, errors.New("unexpected glyph engine fault")
		}
		return androidfont.Run{}, &style.FontAxisRejection{Family: r.Family, Variations: r.Variations}
	}
	out := androidfont.Run{Ascent: float64(r.Size) * .7, Descent: float64(r.Size) * .3}
	for i, c := range r.Text {
		out.Carets = append(out.Carets, androidfont.Caret{Byte: i, Primary: out.Width, Secondary: out.Width})
		out.Glyphs = append(out.Glyphs, androidfont.Glyph{Face: 1, Glyph: uint32(c), X: out.Width})
		out.Width += float64(r.Size) * .5
	}
	out.Carets = append(out.Carets, androidfont.Caret{Byte: len(r.Text), Primary: out.Width, Secondary: out.Width})
	return out, nil
}
func (*recoveryFonts) Raster(k androidfont.MaskKey) (androidfont.Mask, error) {
	alpha := byte(64 + k.Glyph%191)
	return androidfont.Mask{Pixels: ownraster.NewMask(3, 4, []byte{alpha, 255, alpha, 255, 0, 255, 255, 0, 255, alpha, 255, alpha}), Top: -4}, nil
}

type recoveryModel struct {
	Text                      string
	Strict                    bool
	Edits, Recoveries, Clicks int
}
type recoveryMsg struct {
	Kind int
	Text string
}

func TestAndroidFontRecoveryContract(t *testing.T) {
	report := map[string]int{}
	const mixed = "ação 日本語 العربية 😀"
	for _, mode := range []string{"recover", "composition", "generic", "decline", "unchanged", "fatal", "strict"} {
		t.Run(mode, func(t *testing.T) {
			check := func(name string, ok bool) {
				t.Helper()
				if !ok {
					t.Fatal(name)
				}
				report[name] = 1
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			var model atomic.Value
			initial := recoveryModel{Text: "ação", Strict: mode != "generic"}
			model.Store(initial)
			requests := make(chan style.FontAxisRejection, 2)
			allow := make(chan struct{})
			var callbacks atomic.Int32
			p := app.Program[recoveryModel, recoveryMsg]{Initial: initial, Clone: func(m recoveryModel) recoveryModel { return m },
				Feature: app.Reduce[recoveryModel, recoveryMsg, app.None](func(m recoveryModel, msg recoveryMsg) app.Step[recoveryModel, recoveryMsg, app.None] {
					switch msg.Kind {
					case 1:
						m.Text = msg.Text
						m.Edits++
					case 2:
						m.Recoveries++
						if mode != "unchanged" {
							m.Strict = false
						}
					case 3:
						m.Clicks++
					}
					model.Store(m)
					return app.Next[recoveryModel, recoveryMsg, app.None](m)
				}), Controls: func(c *app.Controls[recoveryModel, recoveryMsg]) *ui.FocusScope {
					text := app.BindControl(c, func(m recoveryModel) string { return m.Text }, func(s string) recoveryMsg { return recoveryMsg{Kind: 1, Text: s} })
					font := app.BindControl(c, func(m recoveryModel) style.FontSelection {
						f := style.FontSelection{Family: "app:fixture"}
						if m.Strict {
							f.Variations = "wght=550"
						}
						return f
					}, func(style.FontSelection) recoveryMsg { return recoveryMsg{} })
					editor := ui.TextInput(c.Scope, "Editor", text, ui.ControlOptions{Font: font, AllowIMESurrounding: true})
					warning := app.BindControl(c, func(m recoveryModel) string {
						if m.Recoveries > 0 {
							return "Font axes cleared"
						}
						return "Font unchanged"
					}, func(string) recoveryMsg { return recoveryMsg{} })
					b := ui.ActionButton(c.Scope, "Next", func() { c.Send(recoveryMsg{Kind: 3}) }, ui.ControlOptions{})
					return ui.NewFocusScope(ui.Box("bg-white p-4 gap-2", editor.Root, c.Scope.LiveText(warning, "text-sm text-zinc-900"), b.Root), editor, b)
				}}
			if mode != "strict" {
				p.RecoverFont = func(rejection style.FontAxisRejection) (recoveryMsg, bool) {
					callbacks.Add(1)
					requests <- rejection
					if mode == "recover" {
						select {
						case <-allow:
						case <-ctx.Done():
							return recoveryMsg{}, false
						}
					}
					return recoveryMsg{Kind: 2}, mode != "decline"
				}
			}
			h := androidhost.New(120)
			d := &drawable{}
			d.refs.Store(1)
			if !h.Attach(androidsurface.Info{Epoch: 1, Width: 360, Height: 220, Density: 1}, d) {
				t.Fatal("attach")
			}
			provider := &recoveryFonts{fatal: mode == "fatal"}
			painter, err := nativehost.NewCPUPainter(h, androidfont.SceneFonts{Cache: androidfont.NewCache(provider)})
			if err != nil {
				t.Fatal(err)
			}
			ticket, _ := h.Redraw(1)
			done := make(chan error, 1)
			go func() { done <- app.RunHosted(ctx, p, h, painter) }()
			defer h.Stop()
			wait := func(predicate func() bool) {
				t.Helper()
				for !predicate() {
					select {
					case <-ctx.Done():
						t.Fatal("timed out", mode, h.IMESnapshot(), model.Load())
					case <-time.After(time.Millisecond):
					}
				}
			}
			result := func() error {
				t.Helper()
				select {
				case e := <-done:
					return e
				case <-ctx.Done():
					t.Fatal("no terminal result", mode)
					return ctx.Err()
				}
			}
			if !h.WaitRedraw(ctx, 1, ticket) {
				t.Fatal("initial post")
			}
			wait(func() bool { return len(h.AccessibilitySnapshot().Nodes) == 1 })
			old := h.AccessibilitySnapshot()
			if !h.HardwareKey(1, 0, 61, 0, false, false, false) {
				t.Fatal("initial tab")
			}
			wait(func() bool { return h.IMESnapshot().Active && h.IMESnapshot().Full })
			// Wait for a completed focus frame before editing, with logical text and
			// actual caret/selection captured by the current native InputConnection.
			ime := h.IMESnapshot()
			if ime.View.Text != "ação" {
				t.Fatal("initial editor", ime)
			}
			before := d.pixel.Load()
			op := androidhost.IMECommit
			if mode == "composition" {
				op = androidhost.IMECompose
			}
			if !h.EditIME(ime.Token, op, " 日本語 العربية 😀", 1, 0) {
				t.Fatal("commit rejected")
			}
			if mode == "recover" {
				var rejection style.FontAxisRejection
				select {
				case rejection = <-requests:
				case <-ctx.Done():
					t.Fatal("no recovery callback")
				}
				check("ExactDiagnostic", rejection.Family == "app:fixture" && rejection.Variations == "wght=550")
				m := model.Load().(recoveryModel)
				check("CommittedOnce", m.Text == mixed && m.Edits == 1 && m.Recoveries == 0)
				check("LastGoodPixels", d.pixel.Load() == before && before != 0)
				check("RetiredInput", !h.IMESnapshot().Active && !h.EditIME(ime.Token, androidhost.IMECommit, "!", 1, 0) && len(h.AccessibilitySnapshot().Nodes) == 0 && !h.HardwareKey(1, 0, 61, 0, false, false, false))
				oldTicket, ok := h.Redraw(1)
				if !ok {
					t.Fatal("failed redraw")
				}
				d2 := &drawable{}
				d2.refs.Store(1)
				check("Resize", h.Resize(androidsurface.Info{Epoch: 2, Width: 420, Height: 260, Density: 1}, d2))
				newTicket, ok := h.Redraw(2)
				if !ok {
					t.Fatal("new redraw")
				}
				check("OldReceiptRejected", !h.WaitRedraw(ctx, 1, oldTicket) && !h.AccessibilityClick(1, old.Revision, old.Nodes[0].ID))
				// Negative path: if the renderer merely swallowed the failure, this
				// current epoch would never acquire pixels or usable input.
				short, stop := context.WithTimeout(ctx, 35*time.Millisecond)
				posted := h.WaitRedraw(short, 2, newTicket)
				stop()
				check("NoFakePost", !posted && d2.pixel.Load() == 0 && !h.Touch(2, 1, 7, 10, 10) && !h.HardwareKey(2, 0, 61, 0, false, false, false))
				close(allow)
				check("CurrentPost", h.WaitRedraw(ctx, 2, newTicket) && d2.pixel.Load() != 0)
				wait(func() bool { v := h.AccessibilitySnapshot(); return v.Epoch == 2 && len(v.Nodes) == 1 })
				next := h.AccessibilitySnapshot()
				m = model.Load().(recoveryModel)
				check("ExplicitCorrection", m.Text == mixed && !m.Strict && m.Edits == 1 && m.Recoveries == 1 && callbacks.Load() == 1)
				check("NewSemantics", next.Revision > old.Revision && next.Nodes[0].ID != old.Nodes[0].ID && next.Width == 420 && !h.AccessibilityClick(2, next.Revision, old.Nodes[0].ID))
				check("NewFocus", h.HardwareKey(2, 0, 61, 0, false, false, false))
				wait(func() bool { v := h.IMESnapshot(); return v.Active && v.Full && v.View.Text == mixed })
				fresh := h.IMESnapshot()
				wait(func() bool { return h.AccessibilitySnapshot().Revision > next.Revision })
				beforeEditRevision := h.AccessibilitySnapshot().Revision
				check("NewEditorReceipt", fresh.Token != ime.Token && fresh.View.Cursor == len([]rune(mixed))+1 && fresh.View.Anchor == fresh.View.Cursor && !h.EditIME(ime.Token, androidhost.IMECommit, "!", 1, 0))
				check("ContinuedEdit", h.EditIME(fresh.Token, androidhost.IMECommit, "!", 1, 0))
				wait(func() bool { return model.Load().(recoveryModel).Text == mixed+"!" })
				wait(func() bool { return h.IMESnapshot().View.Text == mixed+"!" })
				check("NoReplay", model.Load().(recoveryModel).Edits == 2 && provider.strictCalls.Load() == 1)
				wait(func() bool {
					s := h.AccessibilitySnapshot()
					return len(s.Nodes) == 1 && s.Revision > beforeEditRevision
				})
				sem := h.AccessibilitySnapshot()
				check("NewAction", h.AccessibilityClick(2, sem.Revision, sem.Nodes[0].ID))
				wait(func() bool { return model.Load().(recoveryModel).Clicks == 1 })
				h.Stop()
				check("Drain", result() == nil && d.refs.Load() == 0 && d2.refs.Load() == 0)
			} else if mode == "composition" {
				wait(func() bool { return model.Load().(recoveryModel).Recoveries == 1 })
				wait(func() bool {
					v := h.AccessibilitySnapshot()
					return len(v.Nodes) == 1 && v.Revision > old.Revision && !h.IMESnapshot().Active
				})
				m := model.Load().(recoveryModel)
				check("PreeditNotCommitted", m.Text == "ação" && m.Edits == 0 && !m.Strict && !h.EditIME(ime.Token, androidhost.IMECommit, "!", 1, 0))
				check("PreeditRefocus", h.HardwareKey(1, 0, 61, 0, false, false, false))
				wait(func() bool { v := h.IMESnapshot(); return v.Active && v.Full && v.View.Text == "ação" })
				check("PreeditRetired", h.IMESnapshot().Token != ime.Token && !h.IMESnapshot().View.Marked)
				h.Stop()
				if e := result(); e != nil {
					t.Fatal(e)
				}
			} else if mode == "generic" {
				wait(func() bool { return model.Load().(recoveryModel).Text == mixed })
				wait(func() bool { return h.IMESnapshot().View.Text == mixed && d.pixel.Load() != before })
				check("Generic", callbacks.Load() == 0 && model.Load().(recoveryModel).Edits == 1)
				h.Stop()
				if e := result(); e != nil {
					t.Fatal(e)
				}
			} else {
				e := result()
				m := model.Load().(recoveryModel)
				if e == nil || m.Text != mixed || m.Edits != 1 || d.pixel.Load() != before {
					t.Fatalf("terminal %s: %v %+v", mode, e, m)
				}
				switch mode {
				case "strict":
					check("Strict", callbacks.Load() == 0 && provider.strictCalls.Load() == 1)
				case "decline":
					check("Decline", callbacks.Load() == 1 && m.Recoveries == 0)
				case "unchanged":
					check("Bounded", callbacks.Load() == 1 && m.Recoveries == 1 && provider.strictCalls.Load() == 2)
				case "fatal":
					check("Unclassified", callbacks.Load() == 0 && strings.Contains(e.Error(), "unexpected glyph engine fault"))
				}
			}
		})
	}
	if dir := os.Getenv("VOA_ANDROID_FONT_RECOVERY_REPORT"); dir != "" {
		b, _ := json.Marshal(report)
		if e := os.WriteFile(filepath.Join(dir, "font-recovery.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%d recovery checks (%d scalars in mixed edit)", len(report), utf8.RuneCountInString(mixed))
}
