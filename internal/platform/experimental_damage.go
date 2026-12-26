//go:build !android && legacysdl && !nativeonly && !sdl3gpu && (linux || (windows && amd64))

package platform

/*
#include "native.h"
int SDL_SetRenderTarget(SDL_Renderer*,SDL_Texture*);
int SDL_RenderSetClipRect(SDL_Renderer*,const NativeRect*);
int SDL_RenderFillRect(SDL_Renderer*,const NativeRect*);
int SDL_SetRenderDrawColor(SDL_Renderer*,uint8_t,uint8_t,uint8_t,uint8_t);
*/
import "C"

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"math"
	"sort"
	"time"
	"unsafe"
)

// ExperimentalDamageStats reports actual submitted damage and work. This
// fixture deliberately uses the existing SDL2 geometry rendering path.
type ExperimentalDamageStats struct {
	Frames, FullFrames, ScrollReuse, DirtyFrames, TranslatedFrames int
	PixelsRerasterized, CommandsDrawn, CommandsConsidered          int64
	Raster, Copy, Present                                          time.Duration
}
type expDrawCommand struct {
	span    vertexSpan
	texture bool
	root    bool
	bounds  Rect
}
type experimentalDamage struct {
	enabled, valid    bool
	target, scratch   *C.SDL_Texture
	root              *Node
	width, height     int
	clip              Rect
	hasDamage         bool
	scroll            int
	commands          []expDrawCommand
	bins              [][]int
	seen              []bool
	selected          []int
	indices           []rendergeo.Index
	stat              ExperimentalDamageStats
	oldTop, oldBottom int
	built             bool
	rowNodes          map[*Node]bool
}

// EnableExperimentalDamage enables the test-only persistent SDL2 target.
func (a *AtlasRenderer) EnableExperimentalDamage() error {
	name, _ := a.w.Backend()
	if name != "software" || a.blend.enabled() {
		return fmt.Errorf("experimental damage requires SDL2 software renderer")
	}
	a.expDamage.enabled = true
	return nil
}

// ExperimentalDamageMetrics returns cumulative compositor counters.
func (a *AtlasRenderer) ExperimentalDamageMetrics() ExperimentalDamageStats { return a.expDamage.stat }

// ExperimentalScrollBy requests a verified integer pixel shift before the next preparation.
func (a *AtlasRenderer) ExperimentalScrollBy(delta int) {
	d := &a.expDamage
	if !d.enabled {
		return
	}
	if !d.valid || d.hasDamage || d.scroll != 0 || delta == 0 || absInt(delta) >= a.w.Height {
		d.invalidate()
		return
	}
	d.oldTop, d.oldBottom = d.edgeBands()
	d.scroll = delta
}
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
func (d *experimentalDamage) close() {
	if d.target != nil {
		C.SDL_DestroyTexture(d.target)
	}
	if d.scratch != nil {
		C.SDL_DestroyTexture(d.scratch)
	}
	*d = experimentalDamage{}
}
func (d *experimentalDamage) invalidate() { d.valid = false; d.scroll = 0; d.hasDamage = false }
func (d *experimentalDamage) prepare(root *Node) {
	if !d.enabled {
		return
	}
	d.root = root
	d.built = false
	if d.scroll == 0 {
		d.invalidate()
	}
}
func unionRect(a, b Rect) Rect {
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return Rect{X: x, Y: y, W: max(a.X+a.W, b.X+b.W) - x, H: max(a.Y+a.H, b.Y+b.H) - y}
}
func (d *experimentalDamage) note(r Rect) {
	if !d.enabled {
		return
	}
	if d.scroll != 0 {
		d.invalidate()
		return
	}
	r = Rect{X: r.X - 3, Y: r.Y - 3, W: r.W + 6, H: r.H + 6}
	if d.hasDamage {
		d.clip = unionRect(d.clip, r)
	} else {
		d.clip = r
		d.hasDamage = true
	}
}
func (d *experimentalDamage) usable(poses []LayerPose) bool {
	if !d.enabled {
		return false
	}
	for _, p := range poses {
		if p.X != 0 || p.Y != 0 || p.Angle != 0 || p.Scale != 1 || p.Opacity != 1 {
			return false
		}
	}
	return true
}

const expTileSize = 64

func clampDamage(r Rect, w, h int) Rect {
	x, y := max(0, math.Floor(r.X)), max(0, math.Floor(r.Y))
	right, bottom := min(float64(w), math.Ceil(r.X+r.W)), min(float64(h), math.Ceil(r.Y+r.H))
	return Rect{X: x, Y: y, W: max(0, right-x), H: max(0, bottom-y)}
}
func intersectDamage(a, b Rect) bool {
	return a.W > 0 && a.H > 0 && b.W > 0 && b.H > 0 && a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}
func (d *experimentalDamage) ensure(a *AtlasRenderer) error {
	w, h := a.w.Width, a.w.Height
	if d.target != nil && (d.width != w || d.height != h) {
		C.SDL_DestroyTexture(d.target)
		d.target = nil
		if d.scratch != nil {
			C.SDL_DestroyTexture(d.scratch)
			d.scratch = nil
		}
		d.invalidate()
	}
	if d.target == nil {
		d.target = C.SDL_CreateTexture(a.w.r, pixelFormat, 2, C.int(w), C.int(h))
		if d.target == nil {
			return sdlError("persistent target")
		}
		if C.SDL_SetTextureBlendMode(d.target, 0) != 0 {
			return sdlError("persistent target blend")
		}
		d.width, d.height = w, h
		d.valid = false
	}
	return nil
}
func (d *experimentalDamage) tileRange(r Rect, visit func(int)) {
	r = clampDamage(r, d.width, d.height)
	if r.W <= 0 || r.H <= 0 {
		return
	}
	cols := (d.width + expTileSize - 1) / expTileSize
	for ty := int(r.Y) / expTileSize; ty <= (int(r.Y+r.H)-1)/expTileSize; ty++ {
		for tx := int(r.X) / expTileSize; tx <= (int(r.X+r.W)-1)/expTileSize; tx++ {
			visit(ty*cols + tx)
		}
	}
}
func (d *experimentalDamage) build(a *AtlasRenderer, poses []LayerPose) error {
	if d.root == nil {
		return fmt.Errorf("no root")
	}
	d.commands = d.commands[:0]
	if d.rowNodes == nil {
		d.rowNodes = make(map[*Node]bool)
	} else {
		clear(d.rowNodes)
	}
	rows := d.rowNodes
	for _, p := range poses {
		rows[p.Node] = true
	}
	// Each command is one node's own geometry, not its subtree. Native order
	// is identical to motionFrame: static solids then static glyphs, followed
	// by solid/glyph commands for each nonoverlapping moving row.
	var walk func(*Node, bool, bool)
	walk = func(n *Node, texture, skipRows bool) {
		if skipRows && rows[n] {
			return
		}
		ranges := a.solidRanges
		if texture {
			ranges = a.texturedRanges
		}
		span := ranges[n]
		if len(n.Children) > 0 {
			first := ranges[n.Children[0]]
			span.End, span.IndexEnd = first.Start, first.IndexStart
		}
		if span.End > span.Start && span.IndexEnd > span.IndexStart {
			pad := max(2., n.Style.RingWidth+2)
			b := n.Bounds
			d.commands = append(d.commands, expDrawCommand{span: span, texture: texture, bounds: Rect{X: b.X - pad, Y: b.Y - pad, W: b.W + 2*pad, H: b.H + 2*pad}, root: n == d.root})
		}
		for _, c := range n.Children {
			walk(c, texture, skipRows)
		}
	}
	walk(d.root, false, true)
	walk(d.root, true, true)
	for _, p := range poses {
		walk(p.Node, false, false)
		walk(p.Node, true, false)
	}
	cols, lines := (d.width+expTileSize-1)/expTileSize, (d.height+expTileSize-1)/expTileSize
	if cap(d.bins) < cols*lines {
		d.bins = make([][]int, cols*lines)
	} else {
		d.bins = d.bins[:cols*lines]
		for i := range d.bins {
			d.bins[i] = d.bins[i][:0]
		}
	}
	for i, c := range d.commands {
		d.tileRange(c.bounds, func(tile int) { d.bins[tile] = append(d.bins[tile], i) })
	}
	if cap(d.seen) < len(d.commands) {
		d.seen = make([]bool, len(d.commands))
	} else {
		d.seen = d.seen[:len(d.commands)]
	}
	d.built = true
	return nil
}

// Clipping a primitive at a drawable edge can change SDL software raster
// rounding. Replaying affected boundary commands after a pixel shift makes
// the retained result bit-identical, instead of leaving stale seam pixels.
func (d *experimentalDamage) edgeBands() (int, int) {
	top, bottom := 0, 0
	for _, c := range d.commands {
		if c.root {
			continue
		}
		b := c.bounds
		if b.Y <= 0 && b.Y+b.H > 0 {
			top = max(top, min(d.height, int(math.Ceil(b.Y+b.H))))
		}
		if b.Y < float64(d.height) && b.Y+b.H >= float64(d.height) {
			bottom = max(bottom, min(d.height, int(math.Ceil(float64(d.height)-b.Y))))
		}
	}
	return top, bottom
}
func (d *experimentalDamage) selectCommands(r Rect) []int {
	clear(d.seen)
	d.selected = d.selected[:0]
	d.tileRange(r, func(tile int) {
		for _, i := range d.bins[tile] {
			if !d.seen[i] {
				d.seen[i] = true
				d.selected = append(d.selected, i)
			}
		}
	})
	sort.Ints(d.selected)
	return d.selected
}
func (d *experimentalDamage) drawCommand(a *AtlasRenderer, c expDrawCommand) error {
	v, i, tex := a.solid, a.solidIndices, (*C.SDL_Texture)(nil)
	if c.texture {
		v, i, tex = a.textured, a.texturedIndices, a.tex
	}
	s := c.span
	d.indices = d.indices[:0]
	for _, k := range i[s.IndexStart:s.IndexEnd] {
		d.indices = append(d.indices, k-rendergeo.Index(s.Start))
	}
	return a.drawGeometry(tex != nil, v[s.Start:s.End], d.indices)
}
func (d *experimentalDamage) drawFull(a *AtlasRenderer, poses []LayerPose, st *AtlasStats) error {
	draw := func(texture *C.SDL_Texture, v []rendergeo.Vertex, indices []rendergeo.Index) error {
		if len(v) == 0 || len(indices) == 0 {
			return nil
		}
		st.GeometryCalls++
		return a.drawGeometry(texture != nil, v, indices)
	}
	if len(poses) == 0 {
		if e := draw(nil, a.solid, a.solidIndices); e != nil {
			return e
		}
		return draw(a.tex, a.textured, a.texturedIndices)
	}
	var solids, text []vertexSpan
	for _, p := range poses {
		solids = append(solids, a.solidRanges[p.Node])
		text = append(text, a.texturedRanges[p.Node])
	}
	if e := draw(nil, a.solid, staticIndices(a.solidIndices, solids)); e != nil {
		return e
	}
	if e := draw(a.tex, a.textured, staticIndices(a.texturedIndices, text)); e != nil {
		return e
	}
	for j, r := range solids {
		if e := draw(nil, a.solid, a.solidIndices[r.IndexStart:r.IndexEnd]); e != nil {
			return e
		}
		tr := text[j]
		if e := draw(a.tex, a.textured, a.texturedIndices[tr.IndexStart:tr.IndexEnd]); e != nil {
			return e
		}
	}
	return nil
}

func asNativeRect(r Rect) C.NativeRect {
	return C.NativeRect{x: C.int(r.X), y: C.int(r.Y), w: C.int(r.W), h: C.int(r.H)}
}

func (a *AtlasRenderer) experimentalDamageFrame(poses []LayerPose, shot string) (AtlasStats, error) {
	d := &a.expDamage
	st := AtlasStats{}
	if !a.ready {
		return st, fmt.Errorf("damage scene not ready")
	}
	if e := d.ensure(a); e != nil {
		return st, e
	}
	if !d.built {
		if e := d.build(a, poses); e != nil {
			return st, e
		}
	}
	w, h := d.width, d.height
	d.stat.Frames++
	var damages []Rect
	full := !d.valid
	scrolled := false
	if full {
		damages = append(damages, Rect{W: float64(w), H: float64(h)})
		d.stat.FullFrames++
	}
	if d.valid && d.scroll != 0 {
		if d.scratch == nil {
			d.scratch = C.SDL_CreateTexture(a.w.r, pixelFormat, 2, C.int(w), C.int(h))
			if d.scratch == nil || C.SDL_SetTextureBlendMode(d.scratch, 0) != 0 {
				return st, sdlError("scroll target")
			}
		}
		if C.SDL_SetRenderTarget(a.w.r, d.scratch) != 0 {
			return st, sdlError("scroll target")
		}
		delta := d.scroll
		// Shift completed prior pixels into a second target. Only the newly
		// exposed strip is rerasterized; source and destination never alias.
		src, dst := C.NativeRect{w: C.int(w), h: C.int(h - absInt(delta))}, C.NativeRect{w: C.int(w), h: C.int(h - absInt(delta))}
		if delta > 0 {
			src.y = C.int(delta)
			top, _ := d.edgeBands()
			bottom := min(h, delta+d.oldBottom)
			if top+bottom >= h {
				damages = append(damages, Rect{W: float64(w), H: float64(h)})
			} else {
				damages = append(damages, Rect{W: float64(w), H: float64(top)}, Rect{Y: float64(h - bottom), W: float64(w), H: float64(bottom)})
			}
		} else {
			dst.y = C.int(-delta)
			_, bottom := d.edgeBands()
			top := min(h, -delta+d.oldTop)
			if top+bottom >= h {
				damages = append(damages, Rect{W: float64(w), H: float64(h)})
			} else {
				damages = append(damages, Rect{W: float64(w), H: float64(top)}, Rect{Y: float64(h - bottom), W: float64(w), H: float64(bottom)})
			}
		}
		if C.SDL_RenderCopy(a.w.r, d.target, unsafe.Pointer(&src), unsafe.Pointer(&dst)) != 0 {
			return st, sdlError("scroll copy")
		}
		d.target, d.scratch = d.scratch, d.target
		d.stat.ScrollReuse++
		scrolled = true
	}
	if d.valid && d.hasDamage {
		damages = append(damages, clampDamage(d.clip, w, h))
	}
	rasterStart := time.Now()
	for _, damage := range damages {
		if damage.W <= 0 || damage.H <= 0 {
			continue
		}
		if C.SDL_SetRenderTarget(a.w.r, d.target) != 0 {
			return st, sdlError("set target")
		}
		clip := asNativeRect(damage)
		if C.SDL_RenderSetClipRect(a.w.r, &clip) != 0 {
			return st, sdlError("damage clip")
		}
		if C.SDL_SetRenderDrawBlendMode(a.w.r, 0) != 0 || C.SDL_SetRenderDrawColor(a.w.r, 0, 0, 0, 255) != 0 || C.SDL_RenderFillRect(a.w.r, &clip) != 0 || C.SDL_SetRenderDrawBlendMode(a.w.r, 1) != 0 {
			return st, sdlError("damage clear")
		}
		if damage.W == float64(w) && damage.H == float64(h) {
			if e := d.drawFull(a, poses, &st); e != nil {
				return st, e
			}
			d.stat.CommandsConsidered += int64(len(d.commands))
			d.stat.CommandsDrawn += int64(len(d.commands))
		} else {
			commands := d.selectCommands(damage)
			d.stat.CommandsConsidered += int64(len(commands))
			for _, id := range commands {
				c := d.commands[id]
				if !intersectDamage(c.bounds, damage) {
					continue
				}
				if e := d.drawCommand(a, c); e != nil {
					return st, e
				}
				d.stat.CommandsDrawn++
				st.GeometryCalls++
			}
		}
		if C.SDL_RenderSetClipRect(a.w.r, nil) != 0 {
			return st, sdlError("reset clip")
		}
		d.stat.PixelsRerasterized += int64(damage.W * damage.H)
		if !full && !scrolled {
			d.stat.DirtyFrames++
		}
	}
	if C.SDL_SetRenderTarget(a.w.r, nil) != 0 {
		return st, sdlError("window target")
	}
	d.stat.Raster += time.Since(rasterStart)
	copyStart := time.Now()
	if C.SDL_RenderCopy(a.w.r, d.target, nil, nil) != 0 {
		return st, sdlError("present copy")
	}
	d.stat.Copy += time.Since(copyStart)
	if shot != "" {
		surf := C.cairo_image_surface_create(0, C.int(w), C.int(h))
		defer C.cairo_surface_destroy(surf)
		C.cairo_surface_flush(surf)
		if C.voa_read_frame(a.w.r, C.int(w), C.int(h), pixelFormat, unsafe.Pointer(C.cairo_image_surface_get_data(surf)), C.cairo_image_surface_get_stride(surf)) != 0 {
			return st, sdlError("damage capture")
		}
		C.cairo_surface_mark_dirty(surf)
		p := C.CString(shot)
		defer C.free(unsafe.Pointer(p))
		if C.cairo_surface_write_to_png(surf, p) != 0 {
			return st, fmt.Errorf("capture failed")
		}
	}
	start := time.Now()
	if C.voa_present(a.w.r) != 0 {
		return st, sdlError("damage present")
	}
	st.Present = time.Since(start)
	d.stat.Present += st.Present
	d.valid = true
	d.scroll = 0
	d.hasDamage = false
	return st, nil
}
