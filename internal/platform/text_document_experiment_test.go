//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/textdoc"
	"github.com/Maxiviper117/voa/style"
)

func TestLargeEditableTextViewport(t *testing.T) {
	dir := os.Getenv("VOA_TEXTDOC_CAPTURE")
	if dir == "" {
		t.Skip("VOA_TEXTDOC_CAPTURE=directory")
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	const n = 1_000_000
	doc, e := textdoc.NewLines(n, func(i int) string {
		return fmt.Sprintf("%07d   Invoices • Olá, café — 日本語 العربية", i)
	})
	if e != nil {
		t.Fatal(e)
	}
	w, e := Open("Large text viewport", 900, 640)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	p := NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	st, e := style.ParseClasses("text-sm text-slate-950")
	if e != nil {
		t.Fatal(e)
	}
	view := NewDocumentViewport(p, doc, st)
	surface := ownraster.New(900, 640)
	surface.Clear(0xffffff)
	bounds := Rect{X: 24, Y: 20, W: 860, H: 594}
	render := func(first, want int, shot string) time.Duration {
		at := time.Now()
		stats, e := view.Render(surface, first, bounds, 22, 0xffffff)
		elapsed := time.Since(at)
		if e != nil || stats.VisibleLines != 27 || stats.ShapedLines != want || stats.GlyphCommands == 0 {
			t.Fatal(stats, e, want)
		}
		if shot != "" {
			f, e := os.Create(filepath.Join(dir, shot))
			if e != nil {
				t.Fatal(e)
			}
			if e = png.Encode(f, surface.Image()); e != nil {
				t.Fatal(e)
			}
			if e = f.Close(); e != nil {
				t.Fatal(e)
			}
		}
		return elapsed
	}
	cold := render(499_999, 27, "document-before.png")
	scroll := render(500_000, 1, "")
	l, _ := doc.LineAt(500_004)
	if e := doc.Replace(textdoc.Position{Line: 500_004, Byte: len(l.Text)}, textdoc.Position{Line: 500_004, Byte: len(l.Text)}, "  • edited"); e != nil {
		t.Fatal(e)
	}
	edit := render(500_000, 1, "document-after.png")
	jump := render(999_969, 27, "")
	var total time.Duration
	for i := range 30 {
		total += render(999_969, 0, "")
		_ = i
	}
	t.Logf("1M logical lines, 27 visible; real own raster + font service cold=%s scroll=%s edit=%s jump=%s warm=%s; shaped lines=27+1+1+27, then zero; not a complete multiline control or soft-wrap editor", cold, scroll, edit, jump, total/30)
}
