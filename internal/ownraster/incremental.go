package ownraster

import (
	"fmt"
	"image"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
)

// GeometryEditKind describes a change to a retained painter-ordered curve.
type GeometryEditKind uint8

const (
	// GeometryUpsert inserts or replaces geometry and paint.
	GeometryUpsert GeometryEditKind = iota
	// GeometryRestyle changes only paint, preserving the compiled coverage.
	GeometryRestyle
	// GeometryRemove removes a curve and exposes the content beneath it.
	GeometryRemove
)

// GeometryEdit addresses an immutable painter-order key. Smaller keys paint
// first; reordering is expressed as an explicit remove/insert with a new key.
// Commands are borrowed only while Apply executes. Restyle uses Color and
// Opacity from Draw; Remove ignores Draw.
type GeometryEdit struct {
	Key  uint64
	Kind GeometryEditKind
	Draw CurveDraw
}

// GeometryDamage reports real work for one completed update. Tiles is borrowed
// until the next Apply; the rectangles are disjoint and clipped to the surface.
type GeometryDamage struct {
	Compiled, RepaintedPixels, ReplayedShapes int
	Tiles                                     []image.Rectangle
}

type retainedCurve struct {
	key     uint64
	mask    StripMask
	color   uint32
	opacity uint8
}

type geometryTile struct {
	clip   image.Rectangle
	curves []*retainedCurve
	dirty  bool
}

type geometryCompileJob struct {
	shape *retainedCurve
	draw  CurveDraw
	old   image.Rectangle
}

type geometryScratch struct {
	path     Path
	coverage CoverageWorkspace
}

// IncrementalGeometry retains exact masks and a painter-ordered spatial index.
// Only changed paths are flattened/rasterized; only old/new affected tiles are
// cleared and composited. Each tile owns disjoint output pixels. It is a
// synchronous single-owner experimental renderer; Apply is a completion fence.
type IncrementalGeometry struct {
	frame        *Surface
	size, nx, ny int
	tiles        []geometryTile
	bands        []geometryTile
	ordered      []*retainedCurve
	shapes       map[uint64]*retainedCurve
	seen         map[uint64]struct{}
	dirty        []int
	rects        []image.Rectangle
	jobs         []geometryCompileJob
	scratch      []geometryScratch
	bg           uint32
	mode         SIMDMode

	phase               uint8
	next                atomic.Uint64
	work, done          chan struct{}
	wg                  sync.WaitGroup
	replays             atomic.Uint64
	closed, initialized bool
}

// NewIncrementalGeometry constructs a retained canvas and persistent workers.
func NewIncrementalGeometry(w, h, tileSize, workers int, background uint32) (*IncrementalGeometry, error) {
	if w <= 0 || h <= 0 || tileSize < 1 || workers < 1 || w > int(^uint(0)>>1)/h {
		return nil, fmt.Errorf("invalid incremental geometry dimensions")
	}
	nx, ny := (w-1)/tileSize+1, (h-1)/tileSize+1
	r := &IncrementalGeometry{
		frame: New(w, h), size: tileSize, nx: nx, ny: ny,
		tiles: make([]geometryTile, nx*ny), bands: make([]geometryTile, ny), shapes: make(map[uint64]*retainedCurve),
		seen: make(map[uint64]struct{}), scratch: make([]geometryScratch, workers), bg: background,
	}
	r.frame.Clear(background)
	for i := range r.tiles {
		x, y := i%nx*tileSize, i/nx*tileSize
		r.tiles[i].clip = image.Rect(x, y, x+min(tileSize, w-x), y+min(tileSize, h-y))
	}
	for i := range r.bands {
		y := i * tileSize
		r.bands[i].clip = image.Rect(0, y, w, y+min(tileSize, h-y))
	}
	if workers > 1 {
		r.work, r.done = make(chan struct{}, workers-1), make(chan struct{}, workers-1)
		for id := 1; id < workers; id++ {
			r.wg.Add(1)
			go func(id int) {
				defer r.wg.Done()
				for range r.work {
					r.runJobs(id)
					r.done <- struct{}{}
				}
			}(id)
		}
	}
	return r, nil
}

// Frame returns a borrowed read-only surface; callers must not mutate pixels
// or read concurrently with Apply. The frame remains owned by the composer.
func (r *IncrementalGeometry) Frame() *Surface { return r.frame }

// Close joins the persistent worker pool and releases retained state.
func (r *IncrementalGeometry) Close() {
	if r.closed {
		return
	}
	r.closed = true
	if r.work != nil {
		close(r.work)
		r.wg.Wait()
	}
	r.tiles = nil
	r.bands = nil
	r.ordered = nil
	r.shapes = nil
	r.scratch = nil
	r.jobs = nil
	r.dirty = nil
	r.rects = nil
	r.seen = nil
	r.frame = nil
}

func (r *IncrementalGeometry) mark(i int) {
	t := &r.tiles[i]
	if !t.dirty {
		t.dirty = true
		r.dirty = append(r.dirty, i)
	}
}

func (r *IncrementalGeometry) region(b image.Rectangle, fn func(int)) {
	if b.Empty() {
		return
	}
	for y := b.Min.Y / r.size; y <= (b.Max.Y-1)/r.size; y++ {
		for x := b.Min.X / r.size; x <= (b.Max.X-1)/r.size; x++ {
			fn(y*r.nx + x)
		}
	}
}

func (r *IncrementalGeometry) removeTile(i int, s *retainedCurve) {
	t := &r.tiles[i]
	at := sort.Search(len(t.curves), func(j int) bool { return t.curves[j].key >= s.key })
	if at == len(t.curves) || t.curves[at] != s {
		panic("incremental geometry index lost shape")
	}
	copy(t.curves[at:], t.curves[at+1:])
	t.curves[len(t.curves)-1] = nil
	t.curves = t.curves[:len(t.curves)-1]
}

func (r *IncrementalGeometry) insertTile(i int, s *retainedCurve) {
	t := &r.tiles[i]
	at := sort.Search(len(t.curves), func(j int) bool { return t.curves[j].key >= s.key })
	t.curves = append(t.curves, nil)
	copy(t.curves[at+1:], t.curves[at:])
	t.curves[at] = s
}

func (r *IncrementalGeometry) updateIndex(s *retainedCurve, old, next image.Rectangle) {
	// Bounds may overlap the same tile even when they don't overlap each
	// other. Compare against tile bounds to avoid unnecessary list edits.
	r.region(old, func(i int) {
		r.mark(i)
		if !next.Overlaps(r.tiles[i].clip) {
			r.removeTile(i, s)
		}
	})
	r.region(next, func(i int) {
		r.mark(i)
		if !old.Overlaps(r.tiles[i].clip) {
			r.insertTile(i, s)
		}
	})
}

func (r *IncrementalGeometry) validate(edits []GeometryEdit) error {
	clear(r.seen)
	for _, e := range edits {
		if _, ok := r.seen[e.Key]; ok {
			return fmt.Errorf("duplicate geometry edit key %d", e.Key)
		}
		r.seen[e.Key] = struct{}{}
		switch e.Kind {
		case GeometryUpsert:
			if e.Draw.Rule != NonZero && e.Draw.Rule != EvenOdd {
				return fmt.Errorf("invalid fill rule")
			}
			if err := validateCurves([]CurveDraw{e.Draw}); err != nil {
				return err
			}
		case GeometryRestyle, GeometryRemove:
			if r.shapes[e.Key] == nil {
				return fmt.Errorf("unknown geometry key %d", e.Key)
			}
		default:
			return fmt.Errorf("invalid geometry edit kind")
		}
	}
	return nil
}

// Apply validates a batch before changing state, then updates coverage and
// recomposes only damage tiles. Paint-only updates never compile geometry.
// Full background changes invalidate every tile without recompiling any mask.
func (r *IncrementalGeometry) Apply(edits []GeometryEdit, background uint32, mode SIMDMode) (GeometryDamage, error) {
	if r.closed {
		return GeometryDamage{}, fmt.Errorf("incremental geometry closed")
	}
	if err := r.validate(edits); err != nil {
		return GeometryDamage{}, err
	}
	r.dirty = r.dirty[:0]
	r.rects = r.rects[:0]
	r.jobs = r.jobs[:0]
	r.mode = mode
	// A dense structural replacement uses linear painter-order rebinning
	// rather than shifting sorted tile lists for thousands of individual
	// moves. The retained masks still compile only for edited curves.
	structural := 0
	for _, e := range edits {
		if e.Kind != GeometryRestyle {
			structural++
		}
	}
	bulk := structural >= 128 && structural >= len(r.shapes)/2
	if !r.initialized || r.bg != background {
		r.initialized = true
		r.bg = background
		for i := range r.tiles {
			r.mark(i)
		}
	}
	for _, e := range edits {
		s := r.shapes[e.Key]
		switch e.Kind {
		case GeometryUpsert:
			if s == nil {
				s = &retainedCurve{key: e.Key}
				r.shapes[e.Key] = s
			}
			r.jobs = append(r.jobs, geometryCompileJob{s, e.Draw, s.mask.Bounds})
		case GeometryRemove:
			if !bulk {
				r.region(s.mask.Bounds, func(i int) { r.mark(i); r.removeTile(i, s) })
			} else {
				r.region(s.mask.Bounds, r.mark)
			}
			delete(r.shapes, e.Key)
		case GeometryRestyle:
			if s.color != e.Draw.Color || s.opacity != e.Draw.Opacity {
				s.color, s.opacity = e.Draw.Color, e.Draw.Opacity
				r.region(s.mask.Bounds, r.mark)
			}
		}
	}
	r.runPhase(0, len(r.jobs))
	compiled := len(r.jobs)
	if !bulk {
		for _, job := range r.jobs {
			r.updateIndex(job.shape, job.old, job.shape.mask.Bounds)
		}
	} else {
		for _, job := range r.jobs {
			r.region(job.old, r.mark)
			r.region(job.shape.mask.Bounds, r.mark)
		}
	}
	// Don't retain the caller's mutable commands through the capacity of jobs.
	clear(r.jobs)
	r.jobs = r.jobs[:0]
	r.replays.Store(0)
	// Once at least 95% of tiles are dirty, favor linear full-width
	// bands and avoid replaying the same shape across dozens of tiny tiles.
	full := len(r.dirty) >= len(r.tiles)-len(r.tiles)/20
	if full || bulk {
		r.prepareIndexAndBands(bulk, full)
	}
	if full {
		for i := range r.tiles {
			r.mark(i)
		}
		// Full-width bands amortize clipping and vector fills when almost
		// every tile is damaged. Coverage is still compiled only for changed paths.
		r.runPhase(2, len(r.bands))
		for i := range r.bands {
			clear(r.bands[i].curves)
			r.bands[i].curves = r.bands[i].curves[:0]
		}
	} else {
		// Adjacent jobs tend to reuse cache lines less when given to
		// independent workers; spatial order also enables damage merging.
		slices.Sort(r.dirty)
		r.runPhase(1, len(r.dirty))
	}
	if full || bulk {
		clear(r.ordered)
		r.ordered = r.ordered[:0]
	}
	pixels := 0
	for _, i := range r.dirty {
		t := &r.tiles[i]
		if !full {
			n := len(r.rects)
			if n > 0 && r.rects[n-1].Min.Y == t.clip.Min.Y && r.rects[n-1].Max.X == t.clip.Min.X {
				r.rects[n-1].Max.X = t.clip.Max.X
			} else {
				r.rects = append(r.rects, t.clip)
			}
		}
		pixels += t.clip.Dx() * t.clip.Dy()
		t.dirty = false
	}
	if full {
		r.rects = append(r.rects, image.Rect(0, 0, r.frame.W, r.frame.H))
	}
	return GeometryDamage{compiled, pixels, int(r.replays.Load()), r.rects}, nil
}

func (r *IncrementalGeometry) prepareIndexAndBands(reindex, full bool) {
	if reindex {
		for i := range r.tiles {
			clear(r.tiles[i].curves)
			r.tiles[i].curves = r.tiles[i].curves[:0]
		}
	}
	for _, s := range r.shapes {
		if !s.mask.Bounds.Empty() && (reindex || s.opacity != 0) {
			r.ordered = append(r.ordered, s)
		}
	}
	slices.SortFunc(r.ordered, func(a, b *retainedCurve) int {
		if a.key < b.key {
			return -1
		}
		if a.key > b.key {
			return 1
		}
		return 0
	})
	for _, s := range r.ordered {
		b := s.mask.Bounds
		if reindex {
			r.region(b, func(i int) { r.tiles[i].curves = append(r.tiles[i].curves, s) })
		}
		if full && s.opacity != 0 {
			for i := b.Min.Y / r.size; i <= (b.Max.Y-1)/r.size; i++ {
				r.bands[i].curves = append(r.bands[i].curves, s)
			}
		}
	}
}

func (r *IncrementalGeometry) runPhase(phase uint8, count int) {
	if count == 0 {
		return
	}
	r.phase = phase
	r.next.Store(0)
	n := min(count, len(r.scratch))
	for i := 1; i < n; i++ {
		r.work <- struct{}{}
	}
	r.runJobs(0)
	for i := 1; i < n; i++ {
		<-r.done
	}
}

func (r *IncrementalGeometry) runJobs(worker int) {
	if r.phase == 0 {
		ws := &r.scratch[worker]
		for {
			i := int(r.next.Add(1)) - 1
			if i >= len(r.jobs) {
				return
			}
			job := r.jobs[i]
			flattenCommands(&ws.path, job.draw.Commands)
			b := pathBounds(&ws.path, r.frame.W, r.frame.H)
			job.shape.color, job.shape.opacity = job.draw.Color, job.draw.Opacity
			ws.coverage.compileBucketsMode(&ws.path, b, job.draw.Rule, &job.shape.mask, r.mode)
		}
	}
	var replay uint64
	for {
		i := int(r.next.Add(1)) - 1
		var t *geometryTile
		if r.phase == 2 {
			if i >= len(r.bands) {
				break
			}
			t = &r.bands[i]
		} else {
			if i >= len(r.dirty) {
				break
			}
			t = &r.tiles[r.dirty[i]]
		}
		clip := t.clip
		for y := clip.Min.Y; y < clip.Max.Y; y++ {
			fillMode(r.frame.Pixels[y*r.frame.W+clip.Min.X:y*r.frame.W+clip.Max.X], r.bg, r.mode)
		}
		for _, s := range t.curves {
			if s.opacity == 0 {
				continue
			}
			m := &s.mask
			r.frame.PaintStrips(m.Bounds.Min.X, m.Bounds.Min.Y, m, s.color, s.opacity, clip, r.mode)
			replay++
		}
	}
	r.replays.Add(replay)
}
