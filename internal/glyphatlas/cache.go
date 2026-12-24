// Package glyphatlas implements a bounded, generation-safe paged R8 coverage atlas.
// It is deliberately renderer-neutral; submission retirement is driven by the
// backend's real completion event, not by frame count.
package glyphatlas

import (
	"errors"
	"fmt"
	"image"
	"math"
)

var (
	// ErrPressure means no writable or evictable page can fit a mask while leases exist.
	ErrPressure = errors.New("glyph atlas page budget is pinned")
	// ErrOversize means the padded mask cannot fit into an individual page.
	ErrOversize = errors.New("glyph exceeds atlas page dimensions")
	// ErrStale means the handle belongs to another cache or an evicted generation.
	ErrStale = errors.New("stale glyph atlas handle")
	// ErrLease means the page was not pinned by the supplied live batch or flight.
	ErrLease = errors.New("missing or released glyph atlas lease")
)

// Config fixes R8 page dimensions, memory budget and transparent mask padding.
// Empty glyph metadata has its own bounded cache; it occupies no page pixels.
type Config struct {
	Width, Height int
	MaxPages      int
	Padding       int
	MaxEmpty      int
}

// Mask is a native antialiased coverage raster, one byte per pixel. The cache
// copies from Stride-separated rows, so caller storage can immediately be reused.
type Mask struct {
	Width, Height, Stride int
	Left, Top             int
	Coverage              []uint8
}

type ownerToken struct{ value byte }

// PageRef identifies a physical page and its lifetime generation. Callers use
// validated page refs to address backend texture arrays; owner is opaque.
type PageRef struct {
	Index      int
	Generation uint64
	owner      *ownerToken
}

// Handle identifies a mask within a page generation. It has no unchecked UV
// accessor: a live Batch or Flight must validate and pin the page first.
type Handle struct {
	page  PageRef
	rect  image.Rectangle
	empty bool
}

// Record contains a generation-safe handle plus native glyph bearings.
type Record struct {
	Handle    Handle
	Left, Top int
}

// Size returns mask dimensions, including any native mask's intrinsic margin.
func (r Record) Size() image.Point { return r.Handle.rect.Size() }

// Region is a validated texel rectangle in an R8 page.
type Region struct {
	Page PageRef
	Rect image.Rectangle
}

// PageInfo identifies an upload revision. Insertions change Revision without
// invalidating earlier coordinates; eviction increments Generation.
type PageInfo struct {
	Page          PageRef
	Width, Height int
	Revision      uint64
}

// Stats reports physical coverage memory, occupancy, and cumulative cache work.
// RasterBytes counts non-padding coverage copied into R8 pages, not GPU traffic.
type Stats struct {
	Pages, Bytes, LiveMasks, EmptyMasks, OccupiedPixels int
	Hits, Misses, Evictions, Pressures, RasterBytes     uint64
	PreparedPins, FlightPins                            int
}

type skyline struct{ x, y, width int }
type page[K comparable] struct {
	generation, revision, lastUse uint64
	pixels                        []uint8
	nodes                         []skyline
	keys                          []K
	occupied                      int
	prepared, flight              int
}

type cacheState[K comparable] struct {
	cfg     Config
	token   *ownerToken
	pages   []page[K]
	entries map[K]Record
	empty   map[K]Record
	clock   uint64
	stats   Stats
}

// Cache owns the R8 backing storage. All methods are serialized by the render
// thread (including actual fence completion callbacks routed to that thread).
// Copies of the wrapper share one cache state; it is not safe for concurrent use.
type Cache[K comparable] struct{ s *cacheState[K] }

// New constructs a lazy paged cache with a strict byte budget.
func New[K comparable](cfg Config) (*Cache[K], error) {
	// Padding is mandatory for filtered GPU sampling. Page limits prevent
	// integer overflow and accidental multi-gigabyte cache configurations.
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 ||
		cfg.MaxPages < 1 || cfg.MaxPages > 256 || cfg.Padding < 1 || cfg.Padding > 16 ||
		cfg.Padding*2 >= min(cfg.Width, cfg.Height) || cfg.MaxEmpty < 0 || cfg.MaxEmpty > 65536 ||
		uint64(cfg.Width)*uint64(cfg.Height)*uint64(cfg.MaxPages) > 256<<20 {
		return nil, fmt.Errorf("invalid R8 atlas budget")
	}
	if cfg.MaxEmpty == 0 {
		cfg.MaxEmpty = 512
	}
	return &Cache[K]{s: &cacheState[K]{
		cfg: cfg, token: &ownerToken{value: 1}, pages: make([]page[K], 0, cfg.MaxPages),
		entries: make(map[K]Record), empty: make(map[K]Record),
	}}, nil
}

// Valid checks generation identity but does NOT pin it. UV use requires a lease.
func (c *Cache[K]) Valid(h Handle) bool { return c.s.valid(h) }

func (c *cacheState[K]) valid(h Handle) bool {
	if h.page.owner != c.token {
		return false
	}
	if h.empty {
		return h.page.Index == -1 && h.rect.Empty()
	}
	return c.validPage(h.page) && !h.rect.Empty() && h.rect.In(image.Rect(0, 0, c.cfg.Width, c.cfg.Height))
}

func (c *cacheState[K]) validPage(ref PageRef) bool {
	return ref.owner == c.token && ref.Index >= 0 && ref.Index < len(c.pages) && c.pages[ref.Index].generation == ref.Generation
}

func (c *cacheState[K]) ref(index int) PageRef {
	return PageRef{Index: index, Generation: c.pages[index].generation, owner: c.token}
}

func (c *cacheState[K]) touch(index int) {
	// Renormalize only at the theoretical uint64 boundary. Relative LRU order
	// matters, absolute tick values do not.
	if c.clock == math.MaxUint64 {
		for i := range c.pages {
			c.pages[i].lastUse /= 2
		}
		c.clock /= 2
	}
	c.clock++
	c.pages[index].lastUse = c.clock
}

// Stats returns a consistent snapshot of memory, leases and activity.
func (c *Cache[K]) Stats() Stats {
	s := c.s
	out := s.stats
	out.Pages = len(s.pages)
	out.Bytes = out.Pages * s.cfg.Width * s.cfg.Height
	out.LiveMasks, out.EmptyMasks = len(s.entries), len(s.empty)
	for i := range s.pages {
		p := &s.pages[i]
		out.OccupiedPixels += p.occupied
		out.PreparedPins += p.prepared
		out.FlightPins += p.flight
	}
	return out
}

type placement struct{ node, x, y, top, waste int }

func (c *cacheState[K]) fit(p *page[K], w, h int) (placement, bool) {
	best := placement{top: math.MaxInt, waste: math.MaxInt}
	for i, n := range p.nodes {
		if n.x+w > c.cfg.Width {
			break
		}
		remaining, y, area := w, n.y, 0
		for j := i; remaining > 0; j++ {
			v := p.nodes[j]
			y = max(y, v.y)
			take := min(remaining, v.width)
			remaining -= take
			area += v.y * take
		}
		if y+h > c.cfg.Height {
			continue
		}
		waste := y*w - area
		if y+h < best.top || (y+h == best.top && waste < best.waste) {
			best = placement{node: i, x: n.x, y: y, top: y + h, waste: waste}
		}
	}
	return best, best.top != math.MaxInt
}

func (c *page[K]) occupy(at placement, w int) {
	end := at.x + w
	// The chosen x starts at an existing skyline node. Replace intersecting
	// nodes with the raised interval, keeping a possible right-hand tail.
	i := at.node
	j := i
	var tail skyline
	for j < len(c.nodes) && c.nodes[j].x < end {
		n := c.nodes[j]
		if n.x+n.width > end {
			tail = skyline{x: end, y: n.y, width: n.x + n.width - end}
		}
		j++
	}
	remove := j - i
	add := 1
	if tail.width > 0 {
		add++
	}
	oldLen := len(c.nodes)
	if add > remove {
		c.nodes = append(c.nodes, make([]skyline, add-remove)...)
	}
	copy(c.nodes[i+add:], c.nodes[j:oldLen])
	c.nodes[i] = skyline{x: at.x, y: at.top, width: w}
	if tail.width > 0 {
		c.nodes[i+1] = tail
	}
	c.nodes = c.nodes[:oldLen+add-remove]
	// Merge equal-height adjacent intervals, keeping the skyline compact.
	n := c.nodes[:0]
	for _, v := range c.nodes {
		if len(n) > 0 && n[len(n)-1].y == v.y {
			n[len(n)-1].width += v.width
		} else {
			n = append(n, v)
		}
	}
	c.nodes = n
}

func (c *cacheState[K]) allocatePage() int {
	c.pages = append(c.pages, page[K]{
		generation: 1, pixels: make([]uint8, c.cfg.Width*c.cfg.Height),
		nodes: []skyline{{width: c.cfg.Width}},
	})
	return len(c.pages) - 1
}

func (c *cacheState[K]) resetPage(index int) {
	p := &c.pages[index]
	for _, key := range p.keys {
		delete(c.entries, key)
	}
	clear(p.keys)
	p.keys = p.keys[:0]
	clear(p.pixels)
	p.nodes = append(p.nodes[:0], skyline{width: c.cfg.Width})
	p.occupied = 0
	p.generation++
	p.revision = 0
	c.stats.Evictions++
}

func (c *cacheState[K]) choose(w, h int) (int, placement, error) {
	// Fill previously used pages before allocating new ones. A flight seals
	// the entire source texture against writes, including unused space.
	index := -1
	var chosen placement
	for i := range c.pages {
		p := &c.pages[i]
		if p.flight != 0 {
			continue
		}
		if at, ok := c.fit(p, w, h); ok {
			if index < 0 || p.occupied > c.pages[index].occupied {
				index, chosen = i, at
			}
		}
	}
	if index >= 0 {
		return index, chosen, nil
	}
	if len(c.pages) < c.cfg.MaxPages {
		index = c.allocatePage()
		at, _ := c.fit(&c.pages[index], w, h)
		return index, at, nil
	}
	for i := range c.pages {
		p := &c.pages[i]
		if p.prepared != 0 || p.flight != 0 || p.generation == math.MaxUint64 {
			continue
		}
		if index < 0 || p.lastUse < c.pages[index].lastUse {
			index = i
		}
	}
	if index < 0 {
		c.stats.Pressures++
		return -1, placement{}, ErrPressure
	}
	c.resetPage(index)
	at, _ := c.fit(&c.pages[index], w, h)
	return index, at, nil
}

func (c *cacheState[K]) put(key K, m Mask) (Record, error) {
	if m.Width < 0 || m.Height < 0 || m.Stride < 0 {
		return Record{}, fmt.Errorf("invalid coverage dimensions")
	}
	if m.Width == 0 || m.Height == 0 {
		if len(c.empty) >= c.cfg.MaxEmpty {
			clear(c.empty)
		}
		r := Record{Handle: Handle{page: PageRef{Index: -1, owner: c.token}, empty: true}, Left: m.Left, Top: m.Top}
		c.empty[key] = r
		return r, nil
	}
	padding := c.cfg.Padding
	if m.Width > c.cfg.Width-2*padding || m.Height > c.cfg.Height-2*padding {
		return Record{}, ErrOversize
	}
	if m.Stride < m.Width || len(m.Coverage) < m.Width ||
		(m.Height-1) > (len(m.Coverage)-m.Width)/m.Stride {
		return Record{}, fmt.Errorf("invalid coverage storage")
	}
	w, h := m.Width+2*padding, m.Height+2*padding
	index, at, err := c.choose(w, h)
	if err != nil {
		return Record{}, err
	}
	p := &c.pages[index]
	p.occupy(at, w)
	r := image.Rect(at.x+padding, at.y+padding, at.x+padding+m.Width, at.y+padding+m.Height)
	for y := 0; y < m.Height; y++ {
		dst := (r.Min.Y+y)*c.cfg.Width + r.Min.X
		copy(p.pixels[dst:dst+m.Width], m.Coverage[y*m.Stride:y*m.Stride+m.Width])
	}
	p.keys = append(p.keys, key)
	p.occupied += w * h
	p.revision++
	c.stats.RasterBytes += uint64(m.Width * m.Height)
	c.touch(index)
	record := Record{Handle: Handle{page: c.ref(index), rect: r}, Left: m.Left, Top: m.Top}
	c.entries[key] = record
	return record, nil
}
