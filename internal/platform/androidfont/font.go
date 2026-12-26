// Package androidfont decodes the native Android text provider contract.
// TextShaper chooses actual fallback faces and visual glyph positions; the
// portable Voa renderer owns paint, clipping, coverage composition and cache.
package androidfont

import (
	"encoding/binary"
	"fmt"
	"image"
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/internal/icons"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/textmask"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/style"
)

// Request configures one single-line native shaping operation in device pixels.
type Request struct {
	Text               string
	Size               float32
	Bold, Mono         bool
	Family, Variations string
}

// Valid bounds native work and excludes unsupported multiline layout.
func (r Request) Valid() bool {
	if !utf8.ValidString(r.Text) || len(r.Text) > 4096 || !(r.Size >= 1 && r.Size <= 1024) || strings.ContainsAny(r.Text, "\r\n\t\x00\u2028\u2029") {
		return false
	}
	if r.Family == "" && r.Variations == "" {
		return true
	}
	family, axes, err := normalizeFont(r.Family, r.Variations)
	return err == nil && family == r.Family && axes == r.Variations && (family != "monospace" || r.Mono)
}

// Glyph refers to a render-owner-scoped native Font identity, not a codepoint.
type Glyph struct {
	Face, Glyph uint32
	X, Y        float64
}

// Caret maps an exact UTF-8 boundary to native primary and secondary bidi positions.
type Caret struct {
	Byte               int
	Primary, Secondary float64
}

// Run contains visual glyphs with positions relative to the line's left edge.
type Run struct {
	Width, Ascent, Descent float64
	Glyphs                 []Glyph
	Carets                 []Caret
}

// MaskKey includes face, font size and exact fractional raster phase.
type MaskKey struct {
	Face, Glyph uint32
	Size        float32
	Phase       uint8
	Foreground  uint32 // opaque RGB, only for color-capable faces
}

// Mask retains immutable grayscale coverage or native premultiplied color plus baseline-relative bounds.
type Mask struct {
	Pixels    *ownraster.Mask
	Left, Top int
	entry     *rendergeo.MaskEntry
}

// Provider is owned by one render thread. Face IDs are never recycled during
// the provider's lifetime, including after Go cache eviction.
type Provider interface {
	Shape(Request) (Run, error)
	Raster(MaskKey) (Mask, error)
}

const maxGlyphs = 16384
const colorFace uint32 = 1 << 31

func validFace(face uint32) bool {
	id := face &^ colorFace
	return id >= 1 && id <= 4096
}

func glyphKey(g Glyph, size float32, phase uint8, rgb uint32) MaskKey {
	k := MaskKey{Face: g.Face, Glyph: g.Glyph, Size: size, Phase: phase}
	if g.Face&colorFace != 0 {
		k.Foreground = rgb & 0xffffff
	}
	return k
}

func finite(v float64) bool     { return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) <= 1<<24 }
func u(b []byte, i int) uint32  { return binary.LittleEndian.Uint32(b[i : i+4]) }
func f(b []byte, i int) float64 { return float64(math.Float32frombits(u(b, i))) }

// UTF16 returns the exact UTF-16 code units submitted to Android's shaping API.
func UTF16(r Request) ([]uint16, error) {
	if !r.Valid() {
		return nil, fmt.Errorf("invalid shaping request")
	}
	return utf16.Encode([]rune(r.Text)), nil
}

// decodeShapeResult accepts the reserved native axis rejection status only
// for a valid explicitly varied request. Malformed responses remain fatal.
func decodeShapeResult(r Request, b []byte) (Run, error) {
	if len(b) == 1 && b[0] == 0xA1 && r.Valid() && r.Variations != "" {
		return Run{}, &style.FontAxisRejection{Family: r.Family, Variations: r.Variations}
	}
	return DecodeRun(r, b)
}

// DecodeRun validates the bounded little-endian JNI payload and translates
// Android's UTF-16 caret boundaries without assuming glyph-to-rune equality.
func DecodeRun(r Request, b []byte) (Run, error) {
	bad := func() (Run, error) { return Run{}, fmt.Errorf("invalid native glyph run") }
	if !r.Valid() || len(b) < 20 {
		return bad()
	}
	ng, nc := int(u(b, 12)), int(u(b, 16))
	if ng < 0 || ng > maxGlyphs || nc != utf8.RuneCountInString(r.Text)+1 || len(b) != 20+ng*16+nc*12 {
		return bad()
	}
	out := Run{Width: f(b, 0), Ascent: f(b, 4), Descent: f(b, 8), Glyphs: make([]Glyph, ng), Carets: make([]Caret, nc)}
	if !finite(out.Width) || !finite(out.Ascent) || !finite(out.Descent) || out.Width < 0 || out.Ascent < 0 || out.Descent < 0 {
		return bad()
	}
	pos := 20
	for i := range out.Glyphs {
		g := Glyph{Face: u(b, pos), Glyph: u(b, pos+4), X: f(b, pos+8), Y: f(b, pos+12)}
		if !validFace(g.Face) || !finite(g.X) || !finite(g.Y) {
			return bad()
		}
		out.Glyphs[i] = g
		pos += 16
	}
	utf16offset, utf8offset := 0, 0
	for i := range out.Carets {
		c := Caret{Byte: utf8offset, Primary: f(b, pos+4), Secondary: f(b, pos+8)}
		if int(u(b, pos)) != utf16offset || !finite(c.Primary) || !finite(c.Secondary) {
			return bad()
		}
		out.Carets[i] = c
		pos += 12
		if utf8offset < len(r.Text) {
			rr, n := utf8.DecodeRuneInString(r.Text[utf8offset:])
			utf8offset += n
			utf16offset++
			if rr > 0xffff {
				utf16offset++
			}
		}
	}
	return out, nil
}

// DecodeMask accepts one packed ALPHA_8 or premultiplied ARGB glyph, not a UI bitmap.
func DecodeMask(b []byte) (Mask, error) {
	if len(b) < 16 {
		return Mask{}, fmt.Errorf("invalid native glyph mask")
	}
	colored := u(b, 0)&colorFace != 0
	w, h := int(u(b, 0)&^colorFace), int(u(b, 4))
	n, e := textmask.Dimensions(w, h)
	if e != nil || (colored && n > 8<<20) {
		return Mask{}, fmt.Errorf("invalid native glyph mask size")
	}
	bytesPerPixel := 1
	if colored {
		bytesPerPixel = 4
	}
	if len(b) != 16+n*bytesPerPixel {
		return Mask{}, fmt.Errorf("invalid native glyph mask size")
	}
	left, top := int(int32(u(b, 8))), int(int32(u(b, 12)))
	if left < -16384 || left > 16384 || top < -16384 || top > 16384 {
		return Mask{}, fmt.Errorf("invalid mask origin")
	}
	if colored {
		if n == 0 {
			return Mask{Left: left, Top: top}, nil
		}
		pixels := make([]uint32, n)
		for i := range pixels {
			pixels[i] = u(b, 16+i*4)
		}
		m, e := ownraster.NewColorGlyph(w, h, pixels)
		return Mask{Pixels: m, Left: left, Top: top}, e
	}
	pixels, e := textmask.Alpha(w, h, b[16:len(b):len(b)])
	return Mask{Pixels: pixels, Left: left, Top: top}, e
}

// Cache is per provider and renderer owner. Eviction preserves all masks already
// held by retained display lists and never changes a native face identity.
type Cache struct {
	provider Provider
	icons    icons.MaskCache
	masks    map[MaskKey]Mask
	runs     map[Request]Run
	bytes    int
	runBytes int
}

// NewCache binds the cache to one provider lifetime.
func NewCache(p Provider) *Cache {
	return &Cache{provider: p, masks: make(map[MaskKey]Mask), runs: make(map[Request]Run)}
}

// Shape reuses immutable native results.
func (c *Cache) Shape(r Request) (Run, error) {
	// Only validated immutable runs enter the cache. The hot hit need
	// not reparse the same optional font axis vector.
	if run, ok := c.runs[r]; ok {
		return run, nil
	}
	if !r.Valid() {
		return Run{}, fmt.Errorf("invalid shaping request")
	}
	run, e := c.provider.Shape(r)
	if e != nil {
		return Run{}, e
	}
	// Upper bound on retained shaped runs, in addition to entry count.
	cost := len(r.Text) + len(r.Family) + len(r.Variations) + len(run.Glyphs)*24 + len(run.Carets)*24
	const budget = 2 << 20
	if len(c.runs) >= 512 || c.runBytes+cost > budget {
		clear(c.runs)
		c.runBytes = 0
	}
	if cost <= budget {
		c.runs[r] = run
		c.runBytes += cost
	}
	return run, nil
}

// Raster reuses phase-specific immutable coverage.
func (c *Cache) Raster(k MaskKey) (Mask, error) {
	if !validFace(k.Face) || k.Foreground > 0xffffff || (k.Face&colorFace == 0 && k.Foreground != 0) || !(k.Size >= 1 && k.Size <= 1024) || k.Phase > 3 {
		return Mask{}, fmt.Errorf("invalid glyph identity")
	}
	if m, ok := c.masks[k]; ok {
		return m, nil
	}
	m, e := c.provider.Raster(k)
	if e != nil {
		return Mask{}, e
	}
	if m.Pixels != nil {
		if m.Pixels.IsColor() != (k.Face&colorFace != 0) {
			return Mask{}, fmt.Errorf("native glyph format mismatch")
		}
		m.entry = &rendergeo.MaskEntry{Mask: m.Pixels, Glyph: true, PPEM: float64(k.Size)}
	}
	cost := m.Pixels.StorageBytes()
	const budget = 24 << 20
	if len(c.masks) >= 4096 || c.bytes+cost > budget {
		clear(c.masks)
		c.bytes = 0
	}
	if cost <= budget {
		c.masks[k] = m
		c.bytes += cost
	}
	return m, nil
}

// Draw appends native glyph masks to the same retained ownraster compositor
// used on desktop. Its device pixel clip also crops the immutable mask.
func (c *Cache) Draw(canvas *ownraster.RetainedCanvas, r Request, x, base float64, clip image.Rectangle, color uint32) (Run, error) {
	run, e := c.Shape(r)
	if e != nil {
		return Run{}, e
	}
	for _, g := range run.Glyphs {
		ix, iy, phase := textmask.Placement(x+g.X, base+g.Y, r.Mono)
		m, e := c.Raster(glyphKey(g, r.Size, phase, color))
		if e != nil {
			return Run{}, e
		}
		if m.Pixels == nil {
			continue
		}
		ox, oy := ix+m.Left, iy+m.Top
		b := image.Rect(ox, oy, ox+m.Pixels.W, oy+m.Pixels.H).Intersect(clip)
		if b.Empty() {
			continue
		}
		p := ownraster.MaskPaint{Mask: m.Pixels, Src: ownraster.Rect{X: float64(b.Min.X - ox), Y: float64(b.Min.Y - oy), W: float64(b.Dx()), H: float64(b.Dy())}, P0: ownraster.Point{X: float64(b.Min.X), Y: float64(b.Min.Y)}, P1: ownraster.Point{X: float64(b.Max.X), Y: float64(b.Min.Y)}, P3: ownraster.Point{X: float64(b.Min.X), Y: float64(b.Max.Y)}, Color: color, Opacity: 255, Glyph: true, PPEM: float64(r.Size)}
		if e = canvas.AddMask(p); e != nil {
			return Run{}, e
		}
	}
	return run, nil
}
