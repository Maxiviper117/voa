//go:build !android && (linux || (windows && amd64))

package platform

/*
#include "native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/glyphatlas"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/style"
)

// PagedTextSpan is a shaped-text request in physical device coordinates.
// Opacity is applied per glyph in painter order, just as the direct mask path.
type PagedTextSpan struct {
	Text        string
	Style       style.Style
	X, Baseline float64
	Clip        image.Rectangle
	Opacity     uint8
}

type pagedGlyphDraw struct {
	record  glyphatlas.Record
	at      image.Point
	rgb     uint32
	opacity uint8
	clip    image.Rectangle
}

// PagedGlyphStats describes actual ordered CPU draws and cache pressure.
type PagedGlyphStats struct {
	Glyphs, Flushes, PressureFlushes, DirectFallbacks int
	Cache                                             glyphatlas.Stats
}

// PagedGlyphPainter is an experimental R8-backed native-font consumer. It
// rasterizes via the same Cairo/HarfBuzz/Pango font identities as AtlasRenderer,
// then reads coverage directly from frozen page rows in ownraster's painter.
// It does not change the legacy SDL/Blend2D/GPU single-texture paths.
type PagedGlyphPainter struct {
	source    *AtlasRenderer
	config    glyphatlas.Config
	fontEpoch uint64
	cache     *glyphatlas.Cache[atlasKey]
	draws     []pagedGlyphDraw
	// Mode selects ownraster's exact blend implementation.
	Mode ownraster.SIMDMode
	// LinearLight opts into exact linear-light grayscale glyph compositing
	// on the opaque sRGB target. The retained R8 coverage remains unchanged.
	LinearLight bool
}

// NewPagedGlyphPainter creates the bounded CPU atlas consumer. The source
// renderer must remain alive on its owning native render thread.
func NewPagedGlyphPainter(source *AtlasRenderer, config glyphatlas.Config) (*PagedGlyphPainter, error) {
	if source == nil {
		return nil, fmt.Errorf("missing native font renderer")
	}
	cache, err := glyphatlas.New[atlasKey](config)
	if err != nil {
		return nil, err
	}
	return &PagedGlyphPainter{source: source, config: config, fontEpoch: source.fontEpoch, cache: cache, draws: make([]pagedGlyphDraw, 0, 256)}, nil
}

// ValidateAtlas validates the independent paged cache.
func (p *PagedGlyphPainter) ValidateAtlas() error { return p.cache.Validate() }

func nativeCoverageMask(a *AtlasRenderer, k atlasKey) (glyphatlas.Mask, error) {
	m := C.raster_glyph_phase(a.fontForGlyph(fontKey{size: float64(k.size), bold: k.bold, mono: k.mono}, k.face), C.ulong(k.glyph), C.int(k.phase))
	if m.pixels != nil {
		defer C.free(unsafe.Pointer(m.pixels))
	}
	out := glyphatlas.Mask{Width: int(m.w), Height: int(m.h), Stride: int(m.w), Left: int(m.left), Top: int(m.top)}
	if m.w == 0 || m.h == 0 {
		return out, nil
	}
	if m.pixels == nil || m.w < 0 || m.h < 0 || int64(m.w)*int64(m.h) > 64<<20 {
		return glyphatlas.Mask{}, fmt.Errorf("native glyph mask allocation or dimensions")
	}
	words := unsafe.Slice(m.pixels, int(m.w)*int(m.h))
	out.Coverage = make([]uint8, len(words))
	for i, word := range words {
		out.Coverage[i] = uint8(word >> 24)
	}
	return out, nil
}

func paintPagedRow(surface *ownraster.Surface, draw pagedGlyphDraw, y int, row []uint8, mode ownraster.SIMDMode, linear bool) {
	y += draw.at.Y
	if y < draw.clip.Min.Y || y >= draw.clip.Max.Y {
		return
	}
	lo, hi := max(draw.at.X, draw.clip.Min.X), min(draw.at.X+len(row), draw.clip.Max.X)
	if lo >= hi {
		return
	}
	dst := surface.Pixels[y*surface.W+lo : y*surface.W+hi]
	coverage := row[lo-draw.at.X : hi-draw.at.X]
	if !linear {
		ownraster.BlendCoverage(dst, coverage, draw.rgb, draw.opacity, mode)
		return
	}
	for i, a := range coverage {
		effective := uint8((uint32(a)*uint32(draw.opacity) + 127) / 255)
		dst[i] = ownraster.BlendGlyphRGB(dst[i], draw.rgb, effective, effective, effective)
	}
}

func paintPagedDirect(surface *ownraster.Surface, draw pagedGlyphDraw, m glyphatlas.Mask, mode ownraster.SIMDMode, linear bool) {
	draw.at = draw.at.Add(image.Pt(m.Left, m.Top))
	for y := 0; y < m.Height; y++ {
		paintPagedRow(surface, draw, y, m.Coverage[y*m.Stride:y*m.Stride+m.Width], mode, linear)
	}
}

func (p *PagedGlyphPainter) syncFontEpoch() error {
	if p.source == nil || p.source.fontEpoch == 0 {
		return fmt.Errorf("font source is closed")
	}
	if p.fontEpoch != p.source.fontEpoch {
		// A rebuilt font service can assign the same numeric face ID to
		// a different face. Drop the old R8 cache before any lookup.
		cache, e := glyphatlas.New[atlasKey](p.config)
		if e != nil {
			return e
		}
		p.cache = cache
		p.fontEpoch = p.source.fontEpoch
	}
	return nil
}

// Paint composites real native text onto a caller-owned opaque surface. Atlas
// pressure causes synchronous ordered batch flushes rather than glyph loss or
// mutation of already-queued UVs. Oversize masks paint directly after flushing
// earlier glyphs, preserving exactly the submitted painter order.
func (p *PagedGlyphPainter) Paint(surface *ownraster.Surface, spans []PagedTextSpan) (st PagedGlyphStats, err error) {
	if e := p.syncFontEpoch(); e != nil {
		return st, e
	}
	if surface == nil || surface.W <= 0 || surface.H <= 0 || len(surface.Pixels) != surface.W*surface.H {
		return st, fmt.Errorf("invalid paged glyph target")
	}
	batch := p.cache.Begin()
	p.draws = p.draws[:0]
	defer func() {
		batch.Close()
		p.draws = p.draws[:0]
		st.Cache = p.cache.Stats()
	}()
	flush := func() error {
		if len(p.draws) == 0 {
			batch.Close()
			batch = p.cache.Begin()
			return nil
		}
		f, err := batch.Submit()
		if err != nil {
			return err
		}
		batch.Close()
		defer f.Complete()
		// This is a synchronous CPU submission. All row reads finish before
		// the completion pin is retired; a future GPU backend would instead
		// keep the flight until its actual completion fence.
		for _, d := range p.draws {
			if err := f.VisitRows(d.record.Handle, func(y int, row []uint8) {
				paintPagedRow(surface, d, y, row, p.Mode, p.LinearLight)
			}); err != nil {
				return err
			}
		}
		st.Flushes++
		p.draws = p.draws[:0]
		batch = p.cache.Begin()
		return nil
	}
	frame := image.Rect(0, 0, surface.W, surface.H)
	for _, span := range spans {
		clip := span.Clip.Intersect(frame)
		if clip.Empty() || span.Opacity == 0 {
			continue
		}
		font := fontKeyFor(span.Style)
		run, e := p.source.shape(font, span.Text)
		if e != nil {
			return st, e
		}
		for _, glyph := range run.glyphs {
			key, x, y := glyphPosition(font, glyph, span.X, span.Baseline)
			draw := pagedGlyphDraw{at: image.Pt(x, y), rgb: uint32(span.Style.FG), opacity: span.Opacity, clip: clip}
			var loaded bool
			var mask glyphatlas.Mask
			var loadErr error
			load := func() (glyphatlas.Mask, error) {
				if !loaded {
					mask, loadErr = nativeCoverageMask(p.source, key)
					loaded = true
				}
				return mask, loadErr
			}
			r, e := batch.Acquire(key, load)
			if errors.Is(e, glyphatlas.ErrPressure) {
				st.PressureFlushes++
				if e = flush(); e != nil {
					return st, e
				}
				r, e = batch.Acquire(key, load)
			}
			if errors.Is(e, glyphatlas.ErrOversize) || errors.Is(e, glyphatlas.ErrPressure) {
				if e = flush(); e != nil {
					return st, e
				}
				m, e := load()
				if e != nil {
					return st, e
				}
				paintPagedDirect(surface, draw, m, p.Mode, p.LinearLight)
				st.DirectFallbacks++
				st.Glyphs++
				continue
			}
			if e != nil {
				return st, e
			}
			if r.Size().X == 0 || r.Size().Y == 0 {
				continue
			}
			draw.record = r
			draw.at = draw.at.Add(image.Pt(r.Left, r.Top))
			p.draws = append(p.draws, draw)
			st.Glyphs++
			if len(p.draws) >= 4096 {
				if e = flush(); e != nil {
					return st, e
				}
			}
		}
	}
	err = flush()
	return st, err
}
