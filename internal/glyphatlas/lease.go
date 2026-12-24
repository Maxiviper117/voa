package glyphatlas

import (
	"fmt"
	"image"
)

type lease[K comparable] struct {
	s      *cacheState[K]
	pins   map[int]uint64
	active bool
	flight bool
}

// Batch pins every page referenced by prepared/retained draw commands. Keep
// it alive as long as those commands can be replayed, even across frames.
type Batch[K comparable] struct{ l *lease[K] }

// Flight pins the exact page generations used by a queued submission until the
// backend reports completion. It also seals page writes during that interval.
type Flight[K comparable] struct{ l *lease[K] }

// Begin starts a fresh preparation batch. Different batches can pin the same
// page; a page cannot be evicted until all owning batches and flights retire.
func (c *Cache[K]) Begin() *Batch[K] {
	return &Batch[K]{l: &lease[K]{s: c.s, active: true, pins: make(map[int]uint64)}}
}

func (c *lease[K]) live() bool { return c != nil && c.active }

// Acquire looks up or rasterizes a mask, then pins its page before returning
// the record. The loader runs only on misses. On pressure, submit/retire an
// earlier batch or use an uncached draw; no existing handle is overwritten.
func (c *Batch[K]) Acquire(key K, load func() (Mask, error)) (Record, error) {
	if c == nil || !c.l.live() {
		return Record{}, ErrLease
	}
	s := c.l.s
	if r, ok := s.entries[key]; ok {
		if err := c.Pin(r.Handle); err != nil {
			return Record{}, err
		}
		s.stats.Hits++
		return r, nil
	}
	if r, ok := s.empty[key]; ok {
		s.stats.Hits++
		return r, nil
	}
	s.stats.Misses++
	if load == nil {
		return Record{}, fmt.Errorf("glyph cache miss without a rasterizer")
	}
	m, err := load()
	if err != nil {
		return Record{}, err
	}
	r, err := s.put(key, m)
	if err != nil {
		return Record{}, err
	}
	if err := c.Pin(r.Handle); err != nil {
		return Record{}, err
	}
	return r, nil
}

// Pin reuses a previously issued handle only if its generation remains live.
// Existing prepared and queued references cannot be silently remapped.
func (c *Batch[K]) Pin(h Handle) error {
	if c == nil || !c.l.live() {
		return ErrLease
	}
	l := c.l
	if !l.s.valid(h) {
		return ErrStale
	}
	if h.empty {
		return nil
	}
	i := h.page.Index
	if _, ok := l.pins[i]; !ok {
		l.pins[i] = h.page.Generation
		l.s.pages[i].prepared++
	}
	l.s.touch(i)
	return nil
}

func (c *lease[K]) close() {
	if !c.live() {
		return
	}
	for i := range c.pins {
		p := &c.s.pages[i]
		if c.flight {
			p.flight--
		} else {
			p.prepared--
		}
	}
	clear(c.pins)
	c.active = false
}

// Close releases the prepared batch only. Already submitted flights retain
// their own pins until their distinct backend completion events.
func (c *Batch[K]) Close() {
	if c != nil {
		c.l.close()
	}
}

// Submit creates independent flight pins before any draw or upload is queued.
// For retained geometry this does NOT release the original preparation batch.
// If submission fails before queuing, the caller may immediately complete this
// flight. If it might have queued, retire only after actual fence/idle completion.
func (c *Batch[K]) Submit() (*Flight[K], error) {
	if c == nil || !c.l.live() {
		return nil, ErrLease
	}
	l := &lease[K]{s: c.l.s, active: true, flight: true, pins: make(map[int]uint64, len(c.l.pins))}
	for i, gen := range c.l.pins {
		if c.l.s.pages[i].generation != gen {
			return nil, ErrStale
		}
		l.pins[i] = gen
	}
	for i := range l.pins {
		l.s.pages[i].flight++
	}
	return &Flight[K]{l: l}, nil
}

// Complete retires this one submission. Call only after its real GPU fence has
// signaled, or after synchronous CPU painting has fully finished. It is
// idempotent; completing another flight cannot retire this one.
func (c *Flight[K]) Complete() {
	if c != nil {
		c.l.close()
	}
}

func (c *lease[K]) page(ref PageRef) (*page[K], error) {
	if !c.live() {
		return nil, ErrLease
	}
	if !c.s.validPage(ref) {
		return nil, ErrStale
	}
	if gen, ok := c.pins[ref.Index]; !ok || gen != ref.Generation {
		return nil, ErrLease
	}
	return &c.s.pages[ref.Index], nil
}

func (c *lease[K]) region(h Handle) (Region, error) {
	if !c.live() {
		return Region{}, ErrLease
	}
	if !c.s.valid(h) {
		return Region{}, ErrStale
	}
	if !h.empty {
		if _, err := c.page(h.page); err != nil {
			return Region{}, err
		}
	}
	return Region{Page: h.page, Rect: h.rect}, nil
}

// Region validates a prepared handle's texel coordinates under its live pin.
// Empty glyphs have no page (Index=-1); no textured command is needed.
func (c *Batch[K]) Region(h Handle) (Region, error) {
	if c == nil {
		return Region{}, ErrLease
	}
	return c.l.region(h)
}

// Region validates a submitted handle under the flight's independent pin.
func (c *Flight[K]) Region(h Handle) (Region, error) {
	if c == nil {
		return Region{}, ErrLease
	}
	return c.l.region(h)
}

// Pages appends the flight's frozen page references in stable index order.
// GPU upload code can use these refs and CopyPage after Submit has sealed them.
func (c *Flight[K]) Pages(dst []PageRef) ([]PageRef, error) {
	if c == nil || !c.l.live() {
		return nil, ErrLease
	}
	for i := range c.l.s.pages {
		if gen, ok := c.l.pins[i]; ok {
			dst = append(dst, PageRef{Index: i, Generation: gen, owner: c.l.s.token})
		}
	}
	return dst, nil
}

// PageInfo returns the flight's frozen upload revision.
func (c *Flight[K]) PageInfo(ref PageRef) (PageInfo, error) {
	if c == nil {
		return PageInfo{}, ErrLease
	}
	p, err := c.l.page(ref)
	if err != nil {
		return PageInfo{}, err
	}
	return PageInfo{Page: ref, Width: c.l.s.cfg.Width, Height: c.l.s.cfg.Height, Revision: p.revision}, nil
}

// CopyPage copies exactly one complete, frozen R8 page into caller-owned
// upload storage. The flight remains pinned until its associated completion.
func (c *Flight[K]) CopyPage(ref PageRef, dst []uint8) (PageInfo, error) {
	info, err := c.PageInfo(ref)
	if err != nil {
		return PageInfo{}, err
	}
	p, _ := c.l.page(ref)
	if len(dst) != len(p.pixels) {
		return PageInfo{}, fmt.Errorf("incorrect R8 upload page size")
	}
	copy(dst, p.pixels)
	return info, nil
}

// VisitRows reads a mask directly from its frozen R8 page, without allocating
// a per-glyph copy. Row data is read-only and borrowed until each callback
// returns; callbacks must not retain it or call back into this atlas.
func (c *Flight[K]) VisitRows(h Handle, visit func(y int, row []uint8)) error {
	if c == nil || visit == nil {
		return ErrLease
	}
	r, err := c.l.region(h)
	if err != nil {
		return err
	}
	if r.Rect.Empty() {
		return nil
	}
	p, _ := c.l.page(r.Page)
	w := c.l.s.cfg.Width
	for y := 0; y < r.Rect.Dy(); y++ {
		start := (r.Rect.Min.Y+y)*w + r.Rect.Min.X
		visit(y, p.pixels[start:start+r.Rect.Dx():start+r.Rect.Dx()])
	}
	return nil
}

// Validate checks packing, transparent borders, entries and pin counters. It
// is intended for assertions and stress tests, not the hot draw path.
func (c *Cache[K]) Validate() error {
	s := c.s
	if len(s.pages) > s.cfg.MaxPages {
		return fmt.Errorf("R8 page budget exceeded")
	}
	live := 0
	for i := range s.pages {
		p := &s.pages[i]
		if p.generation == 0 || p.prepared < 0 || p.flight < 0 || len(p.pixels) != s.cfg.Width*s.cfg.Height {
			return fmt.Errorf("invalid page state %d", i)
		}
		x := 0
		for j, n := range p.nodes {
			if n.x != x || n.width <= 0 || n.y < 0 || n.y > s.cfg.Height || (j > 0 && n.y == p.nodes[j-1].y) {
				return fmt.Errorf("invalid skyline page %d", i)
			}
			x += n.width
		}
		if x != s.cfg.Width {
			return fmt.Errorf("skyline does not cover page %d", i)
		}
		var rectangles []image.Rectangle
		occupied := 0
		for _, k := range p.keys {
			r, ok := s.entries[k]
			if !ok || !s.valid(r.Handle) || r.Handle.page.Index != i {
				return fmt.Errorf("stale page lookup %d", i)
			}
			rect := r.Handle.rect
			pad := rect.Inset(-s.cfg.Padding)
			if !pad.In(image.Rect(0, 0, s.cfg.Width, s.cfg.Height)) {
				return fmt.Errorf("out of bounds glyph padding page %d", i)
			}
			for _, other := range rectangles {
				if pad.Overlaps(other) {
					return fmt.Errorf("overlapping glyph storage page %d", i)
				}
			}
			rectangles = append(rectangles, pad)
			occupied += pad.Dx() * pad.Dy()
			for y := pad.Min.Y; y < pad.Max.Y; y++ {
				for x := pad.Min.X; x < pad.Max.X; x++ {
					if !image.Pt(x, y).In(rect) && p.pixels[y*s.cfg.Width+x] != 0 {
						return fmt.Errorf("nontransparent padding page %d", i)
					}
				}
			}
		}
		if p.occupied != occupied {
			return fmt.Errorf("incorrect occupancy page %d", i)
		}
		live += len(p.keys)
	}
	if live != len(s.entries) || len(s.empty) > s.cfg.MaxEmpty {
		return fmt.Errorf("lookup count does not match storage")
	}
	return nil
}
