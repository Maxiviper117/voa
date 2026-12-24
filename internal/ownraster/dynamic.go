package ownraster

import (
	"fmt"
	"image"
	"sort"
	"sync"
	"sync/atomic"
)

// GeometryDraw is a closed, flattened path in device coordinates, its clip
// bounds and paint. Callers retain ownership and must not mutate it during Render.
type GeometryDraw struct {
	Path    Path
	Bounds  image.Rectangle
	Rule    FillRule
	Color   uint32
	Opacity uint8
}

// DynamicStrategy chooses between independent shape compilation and
// a fused band rasterizer. Both retain exact painter order within each pixel.
type DynamicStrategy uint8

const (
	// DynamicStaged compiles each shape once, then paints disjoint bands.
	DynamicStaged DynamicStrategy = iota
	// DynamicFused compiles clipped paths and paints each band in one pass.
	DynamicFused
	// DynamicTiled paints disjoint square tiles from freshly compiled masks.
	DynamicTiled
	// DynamicTiledCull also skips older paints behind provably opaque tiles.
	DynamicTiledCull
)

// CoverageKernel selects an exact 8x8 sample coverage implementation.
type CoverageKernel uint8

const (
	// CoverageRows is the earlier active-edge, dense-row scan.
	CoverageRows CoverageKernel = iota
	// CoverageEvents emits sparse coverage changes.
	CoverageEvents
	// CoverageBuckets bins quantized crossings by subscanline.
	CoverageBuckets
	// CoverageSIMDBuckets vectorizes intersection evaluation, with scalar fallback.
	CoverageSIMDBuckets
)

// DynamicComposer keeps the scratch and worker pool alive across changed frames.
// Render and Close are synchronous owner-thread operations and are not reentrant.
// All coverage and paint jobs finish before the input or borrowed frame is released.
type DynamicComposer struct {
	w, h, bandRows, workers int
	strategy                DynamicStrategy
	kernel                  CoverageKernel
	mode                    SIMDMode
	background              uint32
	geometry                []GeometryDraw
	curves                  []CurveDraw
	generated               []GeometryDraw
	masks                   []StripMask
	workspaces              []CoverageWorkspace
	scratch                 []StripMask
	frame                   *Surface
	phase                   uint8
	next                    atomic.Uint32
	work                    chan struct{}
	done                    chan struct{}
	wg                      sync.WaitGroup
	closed                  bool
}

// NewDynamicComposer constructs a persistent worker group with reusable scratch.
// CoverageKernel selects the precise reusable coverage implementation.
func NewDynamicComposer(w, h, bandRows, workers int, strategy DynamicStrategy, kernel CoverageKernel) (*DynamicComposer, error) {
	if w <= 0 || h <= 0 || bandRows < 1 || workers < 1 || strategy > DynamicTiledCull || kernel > CoverageSIMDBuckets {
		return nil, fmt.Errorf("invalid dynamic composition parameters")
	}
	r := &DynamicComposer{w: w, h: h, bandRows: bandRows, workers: workers, strategy: strategy, kernel: kernel, workspaces: make([]CoverageWorkspace, workers), scratch: make([]StripMask, workers)}
	if workers > 1 {
		r.work = make(chan struct{}, workers-1)
		r.done = make(chan struct{}, workers-1)
		for i := 1; i < workers; i++ {
			r.wg.Add(1)
			go func(id int) {
				defer r.wg.Done()
				for range r.work {
					r.runJobs(id)
					r.done <- struct{}{}
				}
			}(i)
		}
	}
	return r, nil
}

// Close joins all persistent workers. The owner must finish Render first.
func (r *DynamicComposer) Close() {
	if r.closed {
		return
	}
	r.closed = true
	if r.work != nil {
		close(r.work)
		r.wg.Wait()
	}
	r.masks = nil
	r.generated = nil
	r.workspaces = nil
	r.scratch = nil
}

func (r *DynamicComposer) compile(ws *CoverageWorkspace, op GeometryDraw, b image.Rectangle, m *StripMask) {
	switch r.kernel {
	case CoverageSIMDBuckets:
		ws.compileBucketsMode(&op.Path, b, op.Rule, m, r.mode)
	case CoverageBuckets:
		ws.CompileBuckets(&op.Path, b, op.Rule, m)
	case CoverageEvents:
		ws.CompileEvents(&op.Path, b, op.Rule, m)
	default:
		ws.Compile(&op.Path, b, op.Rule, m)
	}
}

func (r *DynamicComposer) runJobs(id int) {
	ws := &r.workspaces[id]
	if r.phase == 2 {
		for {
			i := int(r.next.Add(1)) - 1
			if i >= len(r.curves) {
				return
			}
			v := r.curves[i]
			out := &r.generated[i]
			flattenCommands(&out.Path, v.Commands)
			out.Bounds = pathBounds(&out.Path, r.w, r.h)
			out.Rule, out.Color, out.Opacity = v.Rule, v.Color, v.Opacity
			if r.strategy != DynamicFused {
				b := out.Bounds
				if out.Opacity == 0 {
					b = image.Rectangle{}
				}
				r.compile(ws, *out, b, &r.masks[i])
			}
		}
	}
	if r.phase == 0 {
		for {
			i := int(r.next.Add(1)) - 1
			if i >= len(r.geometry) {
				return
			}
			op := r.geometry[i]
			b := op.Bounds.Intersect(image.Rect(0, 0, r.w, r.h))
			if op.Opacity == 0 {
				b = image.Rectangle{}
			}
			r.compile(ws, op, b, &r.masks[i])
		}
	}
	if r.strategy == DynamicTiled || r.strategy == DynamicTiledCull {
		r.paintDynamicTiles()
		return
	}
	// Rows are disjoint; their job order is arbitrary. Every band walks the
	// same input sequence so overlapping translucent shapes are never reordered.
	bands := (r.h + r.bandRows - 1) / r.bandRows
	for {
		i := int(r.next.Add(1)) - 1
		if i >= bands {
			return
		}
		y0, y1 := i*r.bandRows, min(r.h, (i+1)*r.bandRows)
		clip := image.Rect(0, y0, r.w, y1)
		fillMode(r.frame.Pixels[y0*r.w:y1*r.w], r.background, r.mode)
		for j, op := range r.geometry {
			if op.Opacity == 0 || !op.Bounds.Overlaps(clip) {
				continue
			}
			var m *StripMask
			if r.strategy == DynamicFused {
				m = &r.scratch[id]
				r.compile(ws, op, op.Bounds.Intersect(clip), m)
			} else {
				m = &r.masks[j]
			}
			r.frame.PaintStrips(m.Bounds.Min.X, m.Bounds.Min.Y, m, op.Color, op.Opacity, clip, r.mode)
		}
	}
}

func (r *DynamicComposer) runPhase(phase uint8) {
	r.phase = phase
	r.next.Store(0)
	for i := 1; i < r.workers; i++ {
		r.work <- struct{}{}
	}
	r.runJobs(0)
	for i := 1; i < r.workers; i++ {
		<-r.done
	}
}

// Render clears and recomposes the complete target from newly supplied geometry.
// No persistent frame or mask cache is used to skip changed work. Mask backing
// slices and scratch capacity are reused. A successful call is a completion fence.
func (r *DynamicComposer) Render(f *Surface, ops []GeometryDraw, bg uint32, mode SIMDMode) error {
	if r.closed || f == nil || f.W != r.w || f.H != r.h || len(f.Pixels) != r.w*r.h {
		return fmt.Errorf("dynamic target unavailable")
	}
	for _, op := range ops {
		if op.Path.open {
			return fmt.Errorf("dynamic paths must be closed before publication")
		}
	}
	r.frame, r.geometry, r.background, r.mode = f, ops, bg, mode
	if r.strategy != DynamicFused {
		if len(r.masks) < len(ops) {
			r.masks = append(r.masks, make([]StripMask, len(ops)-len(r.masks))...)
		}
		r.runPhase(0)
	}
	r.runPhase(1)
	r.frame = nil
	r.geometry = nil
	return nil
}

// RenderCurves parallelizes adaptive flattening and coverage generation before
// ordered band compositing. Unlike Render, it accepts fresh cubic/quadratic
// control points rather than already tessellated edges.
func (r *DynamicComposer) RenderCurves(f *Surface, ops []CurveDraw, bg uint32, mode SIMDMode) error {
	if r.closed || f == nil || f.W != r.w || f.H != r.h || len(f.Pixels) != r.w*r.h {
		return fmt.Errorf("dynamic target unavailable")
	}
	if err := validateCurves(ops); err != nil {
		return err
	}
	if len(r.generated) < len(ops) {
		r.generated = append(r.generated, make([]GeometryDraw, len(ops)-len(r.generated))...)
	}
	if r.strategy != DynamicFused && len(r.masks) < len(ops) {
		r.masks = append(r.masks, make([]StripMask, len(ops)-len(r.masks))...)
	}
	r.frame, r.curves, r.background, r.mode = f, ops, bg, mode
	r.runPhase(2)
	r.curves = nil
	r.geometry = r.generated[:len(ops)]
	r.runPhase(1)
	r.geometry = nil
	r.frame = nil
	return nil
}

// maskCoversTile proves every pixel in clip is part of an opaque interior
// strip. No partial alpha run qualifies, even if all its bytes happen to be 255.
func maskCoversTile(m *StripMask, clip image.Rectangle) bool {
	if m == nil || !clip.In(m.Bounds) || clip.Empty() {
		return false
	}
	row := clip.Min.Y - m.Bounds.Min.Y
	first := sort.Search(len(m.Strips), func(i int) bool { return int(m.Strips[i].Y) >= row })
	x0, x1 := clip.Min.X-m.Bounds.Min.X, clip.Max.X-m.Bounds.Min.X
	y1 := clip.Max.Y - m.Bounds.Min.Y
	for _, s := range m.Strips[first:] {
		y := int(s.Y)
		if y >= y1 {
			break
		}
		if y != row {
			if y > row {
				return false
			}
			continue
		}
		if s.Offset < 0 && int(s.X) <= x0 && int(s.X+s.Length) >= x1 {
			row++
			if row == y1 {
				return true
			}
		}
	}
	return false
}

func (r *DynamicComposer) paintDynamicTiles() {
	size := r.bandRows
	nx, ny := (r.w+size-1)/size, (r.h+size-1)/size
	for {
		i := int(r.next.Add(1)) - 1
		if i >= nx*ny {
			return
		}
		x, y := i%nx*size, i/nx*size
		clip := image.Rect(x, y, min(r.w, x+size), min(r.h, y+size))
		begin, covered := 0, false
		if r.strategy == DynamicTiledCull {
			for j := len(r.geometry) - 1; j >= 0; j-- {
				if r.geometry[j].Opacity == 255 && maskCoversTile(&r.masks[j], clip) {
					begin, covered = j, true
					break
				}
			}
		}
		if !covered {
			for y := clip.Min.Y; y < clip.Max.Y; y++ {
				fillMode(r.frame.Pixels[y*r.w+clip.Min.X:y*r.w+clip.Max.X], r.background, r.mode)
			}
		}
		for j := begin; j < len(r.geometry); j++ {
			op, m := r.geometry[j], &r.masks[j]
			if op.Opacity == 0 || !m.Bounds.Overlaps(clip) {
				continue
			}
			r.frame.PaintStrips(m.Bounds.Min.X, m.Bounds.Min.Y, m, op.Color, op.Opacity, clip, r.mode)
		}
	}
}
