package androidfont

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/platform/textmask"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/style"
)

// SceneFonts adapts Android's native shaping/masks to the production CPU scene.
// A real SDK glyph provider is scoped to its owning JNI callback/thread.
type SceneFonts struct{ Cache *Cache }

// Shape produces native font metrics and phase-exact individual masks.
func (f SceneFonts) Shape(s style.Style, text string) (rendergeo.TextRun, error) {
	if f.Cache == nil {
		return rendergeo.TextRun{}, fmt.Errorf("missing Android glyph cache")
	}
	if s.FontFamily != "" || s.FontVariations != "" {
		return rendergeo.TextRun{}, fmt.Errorf("custom Android font family/axes not implemented")
	}
	req := Request{Text: text, Size: float32(s.Size), Bold: s.Bold, Mono: s.Mono}
	run, e := f.Cache.Shape(req)
	if e != nil {
		return rendergeo.TextRun{}, e
	}
	out := rendergeo.TextRun{Width: run.Width, Height: run.Ascent + run.Descent, BaselineOffset: (run.Ascent - run.Descent) / 2}
	out.CaretX = func(i int) float64 {
		if len(run.Carets) == 0 {
			return 0
		}
		i = max(0, min(i, len(run.Carets)-1))
		return run.Carets[i].Primary
	}
	out.Masks = func(x, baseline float64, emit func(*rendergeo.MaskEntry, float64, float64) error) error {
		for _, g := range run.Glyphs {
			ix, iy, phase := textmask.Placement(x+g.X, baseline+g.Y, req.Mono)
			m, e := f.Cache.Raster(MaskKey{Face: g.Face, Glyph: g.Glyph, Size: req.Size, Phase: phase})
			if e != nil {
				return e
			}
			if m.entry != nil {
				if e = emit(m.entry, float64(ix+m.Left), float64(iy+m.Top)); e != nil {
					return e
				}
			}
		}
		return nil
	}
	return out, nil
}

// Icon fails explicitly until a native/portable SVG glyph coverage provider
// is implemented. No placeholder icon or substitute UI painter is emitted.
func (SceneFonts) Icon(name string, size int) (*rendergeo.MaskEntry, error) {
	return nil, fmt.Errorf("Android SVG mask provider unavailable: %s", name)
}

var _ rendergeo.SceneFonts = SceneFonts{}
