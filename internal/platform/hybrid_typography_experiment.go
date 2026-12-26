//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"image"
	"math"

	"github.com/Maxiviper117/voa/internal/glyphatlas"
	"github.com/Maxiviper117/voa/internal/ownraster"
)

// HybridTypographyOptions controls the experimental final-surface renderer.
// Unknown display geometry defaults to gray. Optical stem darkening is a
// small, bounded physical-pixel request, never a change to glyph advances.
type HybridTypographyOptions struct {
	AA            TextAAContext
	StemDarkening float64
	Contrast      bool
	Background    uint32
}

// HybridTypographyStats describes actual path selection and cache pressure.
type HybridTypographyStats struct {
	Paged                       PagedGlyphStats
	Adaptive                    AdaptiveTextStats
	PagedLabels, AdaptiveLabels int
}

// HybridTypographyPainter is an opt-in own CPU scene painter. It draws
// ordinary text with a bounded paged R8 atlas and linear-light composition;
// small dark-on-light outlined glyphs or explicitly eligible LCD masks use
// the native adaptive path. It preserves text paint order across batch
// boundaries, without populating the old single-texture glyph atlas.
// GPU outline rendering is a separate experimental device path.
type HybridTypographyPainter struct {
	p        *OwnPainter
	paged    *PagedGlyphPainter
	adaptive *AdaptiveTextPainter
	shapes   []ownraster.Command
	spans    []PagedTextSpan
}

// NewHybridTypographyPainter binds existing render-thread-owned fonts.
func NewHybridTypographyPainter(p *OwnPainter, config glyphatlas.Config) (*HybridTypographyPainter, error) {
	if p == nil || p.a == nil {
		return nil, fmt.Errorf("missing hybrid typography font service")
	}
	paged, e := NewPagedGlyphPainter(p.a, config)
	if e != nil {
		return nil, e
	}
	paged.LinearLight = true
	return &HybridTypographyPainter{p: p, paged: paged, adaptive: NewAdaptiveTextPainter(p)}, nil
}

// Render lays out logical authored styles at the window's current physical
// scale, then draws the same geometry through the own software surface.
func (p *HybridTypographyPainter) Render(dst *ownraster.Surface, root *Node, opts HybridTypographyOptions) (HybridTypographyStats, error) {
	if p == nil || root == nil || dst == nil || dst.W <= 0 || dst.H <= 0 || dst.W > math.MaxInt/dst.H || len(dst.Pixels) != dst.W*dst.H {
		return HybridTypographyStats{}, fmt.Errorf("invalid hybrid typography surface")
	}
	defer withScaledStyles(root, p.p.a.w.Metrics().Scale)()
	if e := p.p.measure(root); e != nil {
		return HybridTypographyStats{}, e
	}
	root.Layout(Rect{W: float64(dst.W), H: float64(dst.H)})
	return p.renderPhysical(dst, root, opts)
}

// RenderLaidOut consumes already computed physical bounds and logical styles.
func (p *HybridTypographyPainter) RenderLaidOut(dst *ownraster.Surface, root *Node, opts HybridTypographyOptions) (HybridTypographyStats, error) {
	if p == nil || root == nil || dst == nil || dst.W <= 0 || dst.H <= 0 || dst.W > math.MaxInt/dst.H || len(dst.Pixels) != dst.W*dst.H {
		return HybridTypographyStats{}, fmt.Errorf("invalid hybrid typography surface")
	}
	defer withScaledStyles(root, p.p.a.w.Metrics().Scale)()
	return p.renderPhysical(dst, root, opts)
}

func (p *HybridTypographyPainter) renderPhysical(dst *ownraster.Surface, root *Node, opts HybridTypographyOptions) (st HybridTypographyStats, err error) {
	if math.IsNaN(opts.StemDarkening) || math.IsInf(opts.StemDarkening, 0) || opts.StemDarkening < 0 {
		return st, fmt.Errorf("invalid stem darkening")
	}
	if opts.AA.OpacityKnown && (math.IsNaN(opts.AA.Opacity) || opts.AA.Opacity < 0 || opts.AA.Opacity > 1) {
		return st, fmt.Errorf("invalid text opacity")
	}
	if e := p.paged.syncFontEpoch(); e != nil {
		return st, e
	}
	if e := p.adaptive.syncFontEpoch(); e != nil {
		return st, e
	}
	p.shapes, err = p.p.compileCommands(root, p.shapes, false, true)
	if err != nil {
		return st, err
	}
	dst.Clear(opts.Background)
	dst.Paint(p.shapes, &p.p.Corners)
	p.spans = p.spans[:0]
	// Scope retained span strings to exactly one frame.
	defer func() { clear(p.spans); p.spans = p.spans[:0] }()
	opacity := uint8(255)
	if opts.AA.OpacityKnown {
		opacity = uint8(math.Round(opts.AA.Opacity * 255))
	}
	flush := func() error {
		if len(p.spans) == 0 {
			return nil
		}
		s, e := p.paged.Paint(dst, p.spans)
		st.Paged.Glyphs += s.Glyphs
		st.Paged.Flushes += s.Flushes
		st.Paged.PressureFlushes += s.PressureFlushes
		st.Paged.DirectFallbacks += s.DirectFallbacks
		st.Paged.Cache = s.Cache
		clear(p.spans)
		p.spans = p.spans[:0]
		return e
	}
	frame := image.Rect(0, 0, dst.W, dst.H)
	var visit func(*Node) error
	visit = func(n *Node) error {
		if n.Kind == "icon" {
			return fmt.Errorf("hybrid typography prototype does not draw icons")
		}
		if n.Kind != "box" && n.Label != "" && opacity != 0 {
			bounds := ownRect(n.Bounds)
			clip := textPixelClip(bounds).Intersect(frame)
			if !clip.Empty() {
				k := fontKeyFor(n.Style)
				bg := dst.Pixels[clip.Min.Y*dst.W+clip.Min.X]
				darkening := 0.
				if c := ownraster.AdaptiveGlyphContrast(uint32(n.Style.FG), bg, k.size); c > 0 {
					darkening = opts.StemDarkening * float64(c) / 112
				}
				// Contrast is optional and limited to the adaptive profile.
				// Keep default grayscale-only labels in the safe paged cache.
				useAdaptive := SelectTextAA(opts.AA) != TextGray || StemDarkeningStrength(k.size, darkening) != 0
				if opts.Contrast && ownraster.AdaptiveGlyphContrast(uint32(n.Style.FG), bg, k.size) != 0 {
					useAdaptive = true
				}
				if useAdaptive {
					if e := flush(); e != nil {
						return e
					}
					p.adaptive.AdaptiveContrast = opts.Contrast
					r, e := p.adaptive.PaintLabel(dst, n, opts.AA, darkening)
					if e != nil {
						return e
					}
					st.Adaptive.Gray += r.Gray
					st.Adaptive.LCD += r.LCD
					st.Adaptive.Darkened += r.Darkened
					st.Adaptive.Fallbacks += r.Fallbacks
					st.Adaptive.CacheHits += r.CacheHits
					st.Adaptive.MaskBytes = r.MaskBytes
					st.AdaptiveLabels++
				} else {
					run, e := p.p.shape(k, n.Label)
					if e != nil {
						return e
					}
					x := bounds.X + n.Style.PX
					if n.IsButton() {
						x = bounds.X + (bounds.W-run.width)/2
					}
					baseline := bounds.Y + bounds.H/2 + run.baselineOffset
					p.spans = append(p.spans, PagedTextSpan{Text: n.Label, Style: n.Style, X: x, Baseline: baseline, Clip: clip, Opacity: opacity})
					st.PagedLabels++
				}
			}
		}
		for _, child := range n.Children {
			if e := visit(child); e != nil {
				return e
			}
		}
		return nil
	}
	if e := visit(root); e != nil {
		return st, e
	}
	err = flush()
	return st, err
}

// ValidateAtlas checks the bounded R8 pages used by this renderer.
func (p *HybridTypographyPainter) ValidateAtlas() error { return p.paged.ValidateAtlas() }
