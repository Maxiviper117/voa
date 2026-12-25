//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
*/
import "C"
import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/icons"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
	"math"
	"slices"
	"sync/atomic"
	"time"
	"unsafe"
)

const atlasSize = 1024

var fontGeneration atomic.Uint64
var vkAtlasRevision atomic.Uint64

type atlasKey struct {
	kind, name string
	size       float64
	bold, mono bool
	glyph      uint32
	face       uint32
	phase      uint8
}
type atlasEntry struct {
	x, y, w, h, left, top int
	cpu                   *cpuMaskEntry
}
type fontKey struct {
	size               float64
	bold, mono         bool
	family, variations string
}
type fontRunKey struct {
	font fontKey
	text string
}
type glyphItem struct {
	id      uint32
	x, y    float64
	face    uint32
	cluster int
	advance float64
}
type glyphRun struct {
	glyphs                        []glyphItem
	width, baselineOffset, height float64
	complex                       bool
	resolvedFont                  fontKey
}

// AtlasStats records cache activity, uploads, geometry and timing for an atlas frame.
type AtlasStats struct {
	Deferred                                                                            bool
	NewGlyphs, NewIcons, CacheHits, ShapeMisses, UploadBytes, Quads, GeometryCalls      int
	CPUAtlasBytes, PresentationBytes, DirtyPixels, DirtyTiles, DirectRects, FullRepaint int
	GeometryUploadBytes, DynamicGeometryBytes, StagingBytes                             int
	Layout, Prepare, Submit                                                             time.Duration
	RasterQueue, RasterEnd, TextureUpload, SDLDraw, SDLFlush, Present                   time.Duration
	TileDamage, TileReplay, TileJoin, TileCopy                                          time.Duration
}

// AtlasRenderer caches shaped text, rasterized glyphs and icons for a native window.
type AtlasRenderer struct {
	vkGeometry                                vulkanGeometry
	own                                       *ownCPU
	shapeCoverage                             shapeCoverageState
	fontEpoch                                 uint64
	expDamage                                 experimentalDamage
	expFixedPatch                             bool
	expSolidScratch, expTextScratch           []C.GPUVertex
	expSolidIndexScratch, expTextIndexScratch []C.int
	gpu                                       motionGPU
	blend                                     blendRenderer
	solidRanges, texturedRanges               map[*Node]vertexSpan
	motionSolid, motionText                   []C.GPUVertex
	w                                         *Window
	tex                                       *C.SDL_Texture
	entries                                   map[atlasKey]atlasEntry
	fonts                                     map[fontKey]*C.cairo_scaled_font_t
	runs                                      map[fontRunKey]glyphRun
	complexText                               complexTextShaper
	x, y, row                                 int
	ready                                     bool
	solid, textured                           []C.GPUVertex
	solidIndices, texturedIndices             []C.int
	lastText                                  []C.GPUVertex
	lastIndices                               []C.int
	stats                                     AtlasStats
}

// NewAtlasRenderer creates a renderer bound to the window's graphics resources.
func NewAtlasRenderer(w *Window) (*AtlasRenderer, error) {
	a := &AtlasRenderer{w: w, fontEpoch: fontGeneration.Add(1), entries: map[atlasKey]atlasEntry{}, fonts: map[fontKey]*C.cairo_scaled_font_t{}, runs: map[fontRunKey]glyphRun{}, x: 1, y: 1}
	if w.vulkan != nil {
		a.vkGeometry.atlas = vulkan.Atlas{Pixels: make([]byte, vulkan.AtlasSize*vulkan.AtlasSize), Revision: vkAtlasRevision.Add(1)}
		return a, nil
	}
	if w.cpuPresent != nil {
		return a, nil
	}
	a.tex = C.SDL_CreateTexture(w.r, pixelFormat, 1, atlasSize, atlasSize)
	if a.tex == nil {
		return nil, sdlError("create atlas")
	}
	if C.voa_SetTextureBlendMode(a.tex, 1) != 0 {
		C.SDL_DestroyTexture(a.tex)
		return nil, sdlError("atlas blending")
	}
	return a, nil
}

// Close releases the native fonts and textures owned by the renderer.
func (a *AtlasRenderer) Close() {
	a.fontEpoch = 0
	a.own = nil
	a.expDamage.close()
	a.blend.close()
	a.gpu.close()
	a.complexText.close()
	for _, f := range a.fonts {
		C.cairo_scaled_font_destroy(f)
	}
	if a.tex != nil {
		C.SDL_DestroyTexture(a.tex)
	}
}

// AdaptiveCPU reports whether the renderer uses a retained CPU compositor.
func (a *AtlasRenderer) AdaptiveCPU() bool { return a.own != nil || a.blend.tiled() }

// Counts returns the number of atlas entries and cached shaped runs, respectively.
func (a *AtlasRenderer) Counts() (int, int) { return len(a.entries), len(a.runs) }
func (a *AtlasRenderer) font(k fontKey) *C.cairo_scaled_font_t {
	if f := a.fonts[k]; f != nil {
		return f
	}
	C.select_font(a.w.c, C.bool(k.mono), C.bool(k.bold))
	C.set_text_font_options(a.w.c)
	C.cairo_set_font_size(a.w.c, C.double(k.size))
	f := C.cairo_scaled_font_reference(C.cairo_get_scaled_font(a.w.c))
	a.fonts[k] = f
	return f
}
func (a *AtlasRenderer) shape(k fontKey, text string) (glyphRun, error) {
	var err error
	k, err = a.opticalFontKey(k)
	if err != nil {
		return glyphRun{}, err
	}
	key := fontRunKey{k, text}
	if run, ok := a.runs[key]; ok {
		return run, nil
	}
	a.stats.ShapeMisses++
	if k.complexFont() || needsComplexText(text) {
		out, err := a.shapeComplex(k, text)
		if err != nil {
			return glyphRun{}, err
		}
		a.cacheRun(key, out)
		return out, nil
	}
	f := a.font(k)
	str := C.CString(text)
	defer C.free(unsafe.Pointer(str))
	var n C.int
	var width C.double
	result := C.shape_run(f, str, C.int(k.size), &n, &width)
	if n < 0 || result == nil {
		return glyphRun{}, fmt.Errorf("font shaping failed")
	}
	defer C.free(unsafe.Pointer(result))
	var ext C.FontExtents
	C.cairo_scaled_font_extents(f, &ext)
	out := glyphRun{width: float64(width), baselineOffset: float64(ext.ascent-ext.descent) / 2, height: float64(ext.ascent + ext.descent)}
	for _, g := range unsafe.Slice(result, int(n)) {
		if g.glyph == 0 {
			// Fall back by itemizing rather than painting misleading missing glyph boxes.
			out, err := a.shapeComplex(k, text)
			if err != nil {
				return glyphRun{}, err
			}
			a.cacheRun(key, out)
			return out, nil
		}
		out.glyphs = append(out.glyphs, glyphItem{id: uint32(g.glyph), x: float64(g.x), y: float64(g.y), cluster: int(g.cluster), advance: float64(g.advance)})
	}
	a.cacheRun(key, out)
	return out, nil
}

const maxCachedRunBytes = 4096

func (a *AtlasRenderer) cacheRun(key fontRunKey, out glyphRun) {
	if len(key.text) > maxCachedRunBytes {
		return
	}
	if len(a.runs) >= 512 {
		a.runs = map[fontRunKey]glyphRun{}
	}
	a.runs[key] = out
}

// GlyphCount shapes text at the requested size and counts output glyphs.
func (a *AtlasRenderer) GlyphCount(text string, size int) (int, error) {
	r, e := a.shape(fontKey{size: float64(size)}, text)
	return len(r.glyphs), e
}
func (a *AtlasRenderer) get(k atlasKey) (atlasEntry, error) {
	if e, ok := a.entries[k]; ok {
		a.stats.CacheHits++
		return e, nil
	}
	var m C.Mask
	if k.kind == "icon" {
		if data := icons.SVG(k.name); data != "" {
			s := C.CString(data)
			m = C.svg_mask(s, C.int(k.size))
			C.free(unsafe.Pointer(s))
		} else {
			s := C.CString(k.name)
			m = C.raster_icon(s, C.int(k.size))
			C.free(unsafe.Pointer(s))
		}
		if m.pixels == nil {
			return atlasEntry{}, fmt.Errorf("icon rasterization failed: %s", k.name)
		}
	} else {
		m = C.raster_glyph_phase(a.fontForGlyph(fontKey{size: float64(k.size), bold: k.bold, mono: k.mono}, k.face), C.ulong(k.glyph), C.int(k.phase))
	}
	if m.pixels != nil {
		defer C.free(unsafe.Pointer(m.pixels))
	}
	e := atlasEntry{w: int(m.w), h: int(m.h), left: int(m.left), top: int(m.top)}
	if e.w == 0 || e.h == 0 {
		if a.own != nil && len(a.entries) >= cpuMaskEntries {
			clear(a.entries)
			a.own.maskBytes = 0
		}
		a.entries[k] = e
		return e, nil
	}
	if m.pixels == nil {
		return e, fmt.Errorf("mask allocation failed")
	}
	if a.own != nil {
		return a.storeCPUMask(k, e, m.pixels)
	}
	if a.x+e.w+1 >= atlasSize {
		a.x = 1
		a.y += a.row + 2
		a.row = 0
	}
	if a.y+e.h+1 >= atlasSize || a.x+e.w+1 >= atlasSize {
		return atlasEntry{}, fmt.Errorf("atlas full; no unsafe eviction")
	}
	e.x, e.y = a.x, a.y
	rect := C.NativeRect{x: C.int(e.x), y: C.int(e.y), w: C.int(e.w), h: C.int(e.h)}
	if a.w.vulkan != nil {
		pixels := unsafe.Slice(m.pixels, e.w*e.h)
		for y := 0; y < e.h; y++ {
			for x := 0; x < e.w; x++ {
				a.vkGeometry.atlas.Pixels[(e.y+y)*vulkan.AtlasSize+e.x+x] = byte(pixels[y*e.w+x] >> 24)
			}
		}
		if !a.vkGeometry.atlas.Record(vkAtlasRevision.Add(1), uint32(e.x), uint32(e.y), uint32(e.w), uint32(e.h)) {
			return e, fmt.Errorf("invalid native Vulkan atlas revision")
		}
		a.stats.CPUAtlasBytes += e.w * e.h
	} else if a.blend.enabled() {
		if err := a.blend.upload(e.x, e.y, e.w, e.h, unsafe.Pointer(m.pixels)); err != nil {
			return e, err
		}
		a.stats.CPUAtlasBytes += e.w * e.h
	} else {
		if C.voa_UpdateTexture(a.tex, unsafe.Pointer(&rect), unsafe.Pointer(m.pixels), C.int(e.w*4)) != 0 {
			return e, sdlError("atlas upload")
		}
		a.stats.UploadBytes += e.w * e.h * 4
	}
	a.gpu.dirty = true
	a.x += e.w + 2
	a.row = max(a.row, e.h)
	a.entries[k] = e
	if k.kind == "icon" {
		a.stats.NewIcons++
	} else {
		a.stats.NewGlyphs++
	}
	return e, nil
}

// SDL2 stores color channels as bytes. SDL3 uses normalized floats.
func channel(v uint8) C.ColorChannel { return C.ColorChannel(float64(v) * C.channelMax / 255) }
func vertex(x, y, u, v float64, col Color) C.GPUVertex {
	return C.GPUVertex{
		position:  C.FPoint{x: C.float(x), y: C.float(y)},
		color:     C.VertexColor{r: channel(uint8(col >> 16)), g: channel(uint8(col >> 8)), b: channel(uint8(col)), a: C.channelMax},
		tex_coord: C.FPoint{x: C.float(u), y: C.float(v)},
	}
}

// Cache unit normals so increasing contour precision doesn't add trigonometry
// to each vertex on every layout.
const maxArcSegments = 24

var arcNormals = func() [maxArcSegments + 1][][2]float64 {
	var table [maxArcSegments + 1][][2]float64
	for n := 2; n <= maxArcSegments; n++ {
		for k := 0; k < 4; k++ {
			for i := 0; i <= n; i++ {
				s, c := math.Sincos(float64((k-1)*n+i) * math.Pi / float64(2*n))
				table[n] = append(table[n], [2]float64{c, s})
			}
		}
	}
	return table
}()

// Bound the distance between a circular arc and its chord, subject to a
// vertex budget for unusually large radii.
func arcSegments(r, tolerance float64) int {
	if r < .5 {
		return 0
	}
	return min(maxArcSegments, max(2, int(math.Ceil(math.Pi/(4*math.Acos(1-tolerance/r))))))
}

func (a *AtlasRenderer) vectorFill(b Rect, r float64, col Color) {
	a.fillContour(b, r, col, min(16, arcSegments(min(r, b.W/2, b.H/2), .25)))
}

func (a *AtlasRenderer) fillContour(b Rect, r float64, col Color, segments int) {
	if b.W <= 0 || b.H <= 0 {
		return
	}
	r = min(r, b.W/2, b.H/2)
	offset := len(a.solid)
	if r < 0.5 {
		a.solid = append(a.solid, vertex(b.X, b.Y, 0, 0, col), vertex(b.X+b.W, b.Y, 0, 0, col), vertex(b.X+b.W, b.Y+b.H, 0, 0, col), vertex(b.X, b.Y+b.H, 0, 0, col))
		a.solidIndices = append(a.solidIndices, C.int(offset), C.int(offset+1), C.int(offset+2), C.int(offset), C.int(offset+2), C.int(offset+3))
		return
	}
	// Rounded rectangles have an opaque inset mesh and a half-pixel
	// coverage fringe. Straight axis-aligned rectangles remain exact quads.
	a.solid = append(a.solid, vertex(b.X+b.W/2, b.Y+b.H/2, 0, 0, col))
	centers := [][2]float64{{b.X + b.W - r, b.Y + r}, {b.X + b.W - r, b.Y + b.H - r}, {b.X + r, b.Y + b.H - r}, {b.X + r, b.Y + r}}
	count := 0
	for _, c := range centers {
		for i := 0; i <= segments; i++ {
			normal := arcNormals[segments][count]
			cs, sn := normal[0], normal[1]
			inner := max(0, r-.5)
			outer := r + .5
			edge := vertex(c[0]+cs*outer, c[1]+sn*outer, 0, 0, col)
			edge.color.a = 0
			a.solid = append(a.solid, vertex(c[0]+cs*inner, c[1]+sn*inner, 0, 0, col), edge)
			count++
		}
	}
	for i := 0; i < count; i++ {
		curr := offset + 1 + 2*i
		next := offset + 1 + 2*((i+1)%count)
		a.solidIndices = append(a.solidIndices, C.int(offset), C.int(curr), C.int(next), C.int(curr), C.int(curr+1), C.int(next), C.int(next), C.int(curr+1), C.int(next+1))
	}
}

// border builds three connected strips: outer coverage, stroke and inner
// coverage. An optional fan fills the interior without covering the stroke.
// Keep this topology in sync with border_size in blend_bridge.cc.
func (a *AtlasRenderer) vectorBorder(b Rect, radius, width float64, stroke, background Color) {
	r := min(radius, b.W/2, b.H/2)
	segments := arcSegments(r, .05)
	if 2*width >= min(b.W, b.H) {
		a.fillContour(b, r, stroke, segments)
		return
	}
	base := len(a.solid)
	inner := max(0, r-width)
	// Matching normals keep the contours concentric even when their
	// individual tessellation tolerances would give different counts.
	count := 4 * (segments + 1)
	fringe := min(.5, width/2)
	inset := min(fringe, (min(b.W, b.H)-2*width)/2)
	if inner > 0 {
		inset = min(inset, inner)
	}
	i := 0
	for _, corner := range [4][4]float64{
		{b.X + b.W, b.Y, 1, -1}, {b.X + b.W, b.Y + b.H, 1, 1},
		{b.X, b.Y + b.H, -1, 1}, {b.X, b.Y, -1, -1},
	} {
		x, y, sx, sy := corner[0], corner[1], corner[2], corner[3]
		for j := 0; j <= segments; j++ {
			nx, ny := sx, sy
			if segments > 0 {
				normal := arcNormals[segments][i]
				nx, ny = normal[0], normal[1]
			}
			ox, oy := x+(nx-sx)*r, y+(ny-sy)*r
			ix, iy := x-sx*width+(nx-sx)*inner, y-sy*width+(ny-sy)*inner
			out := vertex(ox+nx*fringe, oy+ny*fringe, 0, 0, stroke)
			out.color.a = 0
			edge := vertex(ox-nx*fringe, oy-ny*fringe, 0, 0, stroke)
			if inner == 0 {
				nx, ny = sx, sy
			}
			in := vertex(ix-nx*inset, iy-ny*inset, 0, 0, background)
			if background == 0 {
				in.color = out.color
			}
			a.solid = append(a.solid, out, edge,
				vertex(ix+nx*inset, iy+ny*inset, 0, 0, stroke), in)
			curr := C.int(base + 4*i)
			next := curr + 4
			i++
			if i == count {
				next = C.int(base)
			}
			a.solidIndices = append(a.solidIndices,
				curr, curr+1, next, next, curr+1, next+1,
				curr+1, curr+2, next+1, next+1, curr+2, next+2,
				curr+2, curr+3, next+2, next+2, curr+3, next+3)
			if background != 0 {
				a.solidIndices = append(a.solidIndices, curr+3, next+3, C.int(base+4*count))
			}
		}
	}
	if background != 0 {
		a.solid = append(a.solid, vertex(b.X+b.W/2, b.Y+b.H/2, 0, 0, background))
	}
}

func (a *AtlasRenderer) shapes(n *Node) {
	start, indexStart := len(a.solid), len(a.solidIndices)
	clips := a.shapeCoverage.clipCount
	defer func() {
		if a.shapeCoverage.clippedLayers != nil {
			a.shapeCoverage.clippedLayers[n] = a.shapeCoverage.clipCount != clips
		}
		if a.expFixedPatch && n.Kind == "input" && n.Caret >= 0 && len(a.solid) > start {
			a.solid, a.solidIndices = experimentReserve(a.solid, a.solidIndices, start, 16, 48)
		}
		a.solidRanges[n] = vertexSpan{start, len(a.solid), indexStart, len(a.solidIndices)}
	}()
	a.nodeShapes(n, n.Style)
	for _, c := range n.Children {
		a.shapes(c)
	}
}

func (a *AtlasRenderer) nodeShapes(n *Node, s style.Style) {
	a.shapeCoverage.clip = n.Clip
	defer func() { a.shapeCoverage.clip = nil }()
	b := n.Bounds
	if rw := s.RingWidth; rw > 0 {
		a.border(Rect{X: b.X - rw, Y: b.Y - rw, W: b.W + 2*rw, H: b.H + 2*rw}, s.Radius+rw, rw, s.RingColor, 0)
	}
	if s.Border {
		bw := s.BorderWidth
		if bw <= 0 {
			bw = 1
		}
		a.border(b, s.Radius, bw, s.Stroke, s.BG)
	} else if s.BG != 0 {
		a.fill(b, s.Radius, s.BG)
	}
	if n.Kind == "input" && n.Caret >= 0 {
		run, err := a.shape(fontKeyFor(s), n.Label)
		if err == nil {
			f := a.w.Metrics().Scale
			if n.SelectionStart < n.SelectionEnd {
				// Use shaped caret geometry so fractional text placement agrees with drawing.
				x1 := min(b.X+b.W-3*f, b.X+s.PX+a.glyphCaretX(fontKeyFor(s), n.Label, run, n.SelectionStart))
				x2 := min(b.X+b.W-3*f, b.X+s.PX+a.glyphCaretX(fontKeyFor(s), n.Label, run, n.SelectionEnd))
				a.fill(Rect{X: min(x1, x2), Y: b.Y + 5*f, W: max(0, max(x1, x2)-min(x1, x2)), H: max(0, b.H-10*f)}, 0, namedColor("indigo-200"))
			}
			cx := min(b.X+b.W-3*f, b.X+s.PX+a.glyphCaretX(fontKeyFor(s), n.Label, run, n.Caret)+f)
			a.fill(Rect{X: cx, Y: b.Y + 9*f, W: 1.5 * f, H: max(0, b.H-18*f)}, 0, namedColor("indigo-300"))
		}
	}
}
func (a *AtlasRenderer) quad(e atlasEntry, x, y float64, col Color, clip Rect) {
	if e.w <= 0 || e.h <= 0 {
		return
	}
	x = math.Round(x)
	y = math.Round(y)
	w, h := float64(e.w), float64(e.h)
	l, t := max(x, clip.X), max(y, clip.Y)
	r, b := min(x+w, clip.X+clip.W), min(y+h, clip.Y+clip.H)
	if r <= l || b <= t {
		return
	}
	u1, v1 := (float64(e.x)+l-x)/atlasSize, (float64(e.y)+t-y)/atlasSize
	u2, v2 := (float64(e.x)+r-x)/atlasSize, (float64(e.y)+b-y)/atlasSize
	o := len(a.textured)
	if a.own != nil {
		a.own.register(o, e.cpu, ownraster.Rect{X: l - x, Y: t - y, W: r - l, H: b - t})
	}
	a.textured = append(a.textured, vertex(l, t, u1, v1, col), vertex(r, t, u2, v1, col), vertex(r, b, u2, v2, col), vertex(l, b, u1, v2, col))
	a.texturedIndices = append(a.texturedIndices, C.int(o), C.int(o+1), C.int(o+2), C.int(o), C.int(o+2), C.int(o+3))
	a.stats.Quads++
}
func (a *AtlasRenderer) contents(n *Node) error {
	start, indexStart := len(a.textured), len(a.texturedIndices)
	defer func() {
		if a.expFixedPatch && n.Kind == "input" && n.Caret >= 0 {
			a.textured, a.texturedIndices = experimentReserve(a.textured, a.texturedIndices, start, 64, 96)
		}
		a.texturedRanges[n] = vertexSpan{start, len(a.textured), indexStart, len(a.texturedIndices)}
	}()
	s, b := n.Style, n.Bounds
	paintClip := b
	if n.Clip != nil {
		paintClip = scene.Intersect(b, *n.Clip)
	}
	if n.Kind == "icon" {
		size := int(min(b.W, b.H))
		if size > 0 {
			e, err := a.get(atlasKey{kind: "icon", name: n.Label, size: float64(size)})
			if err != nil {
				return err
			}
			a.quad(e, b.X+(b.W-float64(size))/2, b.Y+(b.H-float64(size))/2, s.FG, paintClip)
		}
	} else if n.Kind != "box" && n.Label != "" {
		k := fontKeyFor(s)
		run, err := a.shape(k, n.Label)
		if err != nil {
			return err
		}
		x := b.X + s.PX
		if n.IsButton() {
			x = b.X + (b.W-run.width)/2
		}
		base := b.Y + b.H/2 + run.baselineOffset
		clip := textPixelClip(paintClip)
		textClip := Rect{X: float64(clip.Min.X), Y: float64(clip.Min.Y), W: float64(clip.Dx()), H: float64(clip.Dy())}
		for _, g := range run.glyphs {
			key, gx, gy := glyphPosition(k, g, x, base)
			e, err := a.get(key)
			if err != nil {
				return err
			}
			a.quad(e, float64(gx+e.left), float64(gy+e.top), s.FG, textClip)
		}
	}
	for _, c := range n.Children {
		if err := a.contents(c); err != nil {
			return err
		}
	}
	return nil
}
func (a *AtlasRenderer) measure(n *Node) error {
	if n.Kind != "box" && n.Kind != "icon" && n.Label != "" {
		s := n.Style
		run, err := a.shape(fontKeyFor(s), n.Label)
		if err != nil {
			return err
		}
		n.MeasuredWidth = math.Ceil(run.width) + 3*a.w.Metrics().Scale
		n.MeasuredHeight = math.Ceil(run.height)
	}
	for _, child := range n.Children {
		if err := a.measure(child); err != nil {
			return err
		}
	}
	return nil
}

// Frame renders the tree with optional layout and screenshot capture.
func (a *AtlasRenderer) Frame(root *Node, layout bool, shot string) (AtlasStats, error) {
	s := a.w.state
	if s == nil {
		return a.frame(root, layout, shot, false)
	}
	err := a.checkDrawable()
	layout = layout || root != s.root
	same := !layout && s.valid && s.static && shot == ""
	s.valid = false
	s.root = root
	var st AtlasStats
	if err == nil {
		st, err = a.frame(root, layout, shot, same)
	}
	if a.recoverable(err) {
		if e := a.rebuild(true, a.w.Width, a.w.Height); e != nil {
			return st, e
		}
		st, err = a.frame(root, true, shot, false)
	}
	if err == nil && !st.Deferred {
		s.valid = true
		s.static = true
		s.poses = nil
		a.lastText = append(a.lastText[:0], a.textured...)
		a.lastIndices = append(a.lastIndices[:0], a.texturedIndices...)
		if a.own != nil {
			a.own.rememberRefs()
		}
	}
	return st, err
}

func (a *AtlasRenderer) frame(root *Node, layout bool, shot string, same bool) (AtlasStats, error) {
	a.vkGeometry.invalidate()
	defer a.withScaledStyles(root)()
	a.stats = AtlasStats{}
	if a.own != nil {
		a.own.invalidateStatic()
	}
	if layout || !a.ready {
		a.gpu.invalidate()
		t := time.Now()
		if err := a.measure(root); err != nil {
			return a.stats, err
		}
		root.Layout(Rect{X: 0, Y: 0, W: float64(a.w.Width), H: float64(a.w.Height)})
		a.stats.Layout = time.Since(t)
		a.solidRanges = map[*Node]vertexSpan{}
		a.resetShapeClipping()
		a.shapeCoverage.group = 0
		a.solid = a.solid[:0]
		a.solidIndices = a.solidIndices[:0]
		a.shapes(root)
		a.ready = true
	}
	t := time.Now()
	a.texturedRanges = map[*Node]vertexSpan{}
	a.textured = a.textured[:0]
	a.texturedIndices = a.texturedIndices[:0]
	if a.own != nil {
		a.own.resetRefs()
	}
	if err := a.contents(root); err != nil {
		return a.stats, err
	}
	if a.w.state != nil {
		if same && slices.Equal(a.textured, a.lastText) && slices.Equal(a.texturedIndices, a.lastIndices) && (a.own == nil || a.own.sameRefs()) {
			return a.stats, nil
		}
		a.gpu.invalidate()
	}
	a.stats.Prepare = time.Since(t)
	t = time.Now()
	a.vkGeometry.capture = shot != ""
	if err := a.beginGeometry(); err != nil {
		return a.stats, err
	}
	draw := func(textured bool, v []C.GPUVertex, i []C.int) error {
		if len(v) == 0 || len(i) == 0 {
			return nil
		}
		if err := a.drawGeometry(textured, v, i); err != nil {
			return err
		}
		a.stats.GeometryCalls++
		return nil
	}
	if err := draw(false, a.solid, a.solidIndices); err != nil {
		return a.stats, err
	}
	if err := draw(true, a.textured, a.texturedIndices); err != nil {
		return a.stats, err
	}
	if a.blend.enabled() {
		a.stats.RasterQueue = time.Since(t)
	}
	if err := a.finishGeometry(&a.stats); err != nil {
		return a.stats, err
	}
	if a.w.vulkan != nil {
		if !a.stats.Deferred && shot != "" {
			if err := a.w.captureVulkan(shot); err != nil {
				return a.stats, err
			}
		}
		a.stats.Submit = time.Since(t)
		return a.stats, nil
	}
	if a.w.cpuPresent != nil {
		if shot != "" {
			if err := a.w.cpuPresent.capture(shot, a.w.Width, a.w.Height); err != nil {
				return a.stats, err
			}
		}
		a.stats.Submit = time.Since(t)
		return a.stats, nil
	}
	if shot != "" {
		surf := C.cairo_image_surface_create(0, C.int(a.w.Width), C.int(a.w.Height))
		defer C.cairo_surface_destroy(surf)
		C.cairo_surface_flush(surf)
		if C.voa_read_frame(a.w.r, C.int(a.w.Width), C.int(a.w.Height), pixelFormat, unsafe.Pointer(C.cairo_image_surface_get_data(surf)), C.cairo_image_surface_get_stride(surf)) != 0 {
			return a.stats, sdlError("read geometry")
		}
		C.cairo_surface_mark_dirty(surf)
		p := C.CString(shot)
		defer C.free(unsafe.Pointer(p))
		if C.cairo_surface_write_to_png(surf, p) != 0 {
			return a.stats, fmt.Errorf("capture failed")
		}
	}
	presentStart := time.Now()
	if C.voa_present(a.w.r) != 0 {
		return a.stats, sdlError("present")
	}
	a.stats.Present = time.Since(presentStart)
	a.stats.Submit = time.Since(t)
	return a.stats, nil
}

// ValidateAtlas checks the consistency of cached atlas entries.
func (a *AtlasRenderer) ValidateAtlas() error {
	if a.own != nil {
		for k, e := range a.entries {
			if e.w <= 0 || e.h <= 0 {
				continue
			}
			if e.cpu == nil || e.cpu.mask == nil || e.cpu.mask.W != e.w || e.cpu.mask.H != e.h {
				return fmt.Errorf("invalid CPU mask: %+v", k)
			}
		}
		if a.own.maskBytes > cpuMaskBudget || len(a.entries) > cpuMaskEntries {
			return fmt.Errorf("CPU mask cache limit")
		}
		return nil
	}
	type pair struct {
		k atlasKey
		e atlasEntry
	}
	var slots []pair
	for k, v := range a.entries {
		if v.w <= 0 || v.h <= 0 {
			continue
		}
		if v.x < 1 || v.y < 1 || v.x+v.w >= atlasSize || v.y+v.h >= atlasSize {
			return fmt.Errorf("out-of-bounds atlas entry: %+v", k)
		}
		slots = append(slots, pair{k, v})
	}
	for i, x := range slots {
		for _, y := range slots[i+1:] {
			if x.e.x < y.e.x+y.e.w && y.e.x < x.e.x+x.e.w && x.e.y < y.e.y+y.e.h && y.e.y < x.e.y+x.e.h {
				return fmt.Errorf("atlas slot overlap: %+v and %+v", x.k, y.k)
			}
		}
	}
	return nil
}
