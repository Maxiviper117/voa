package ownraster

import (
	"cmp"
	"fmt"
	"image"
	"math/bits"
	"slices"
	"sync"
	"sync/atomic"
)

type paintTile struct {
	clip  image.Rectangle
	spans []drawSpan
	cost  int64
}

// TileComposer compiles positioned coverage into cache-local, preclipped
// commands. Immutable commands preserve painter order in each disjoint tile.
// Source opacity is folded into edge alpha at compile time. Workers share no
// pixels, and each tile is painted before the borrowed framebuffer is released.
type TileComposer struct {
	w, h, size                     int
	tiles                          []paintTile
	ordered                        []int
	scaled                         [][]uint8
	mode                           SIMDMode
	frame                          *Surface
	background                     uint32
	next                           atomic.Uint32
	workers                        int
	work                           chan struct{}
	done                           chan struct{}
	wg                             sync.WaitGroup
	original, surviving, spanCount int64
}

// NewTileComposer builds a fixed-size tile display list. Optional exact
// occlusion eliminates pixels fully covered by a later opaque interior.
func NewTileComposer(w, h, size, workers int, ops []DrawOp, cull bool) (*TileComposer, error) {
	if w <= 0 || h <= 0 || size < 16 || workers < 1 {
		return nil, fmt.Errorf("invalid tile configuration")
	}
	nx, ny := (w+size-1)/size, (h+size-1)/size
	c := &TileComposer{w: w, h: h, size: size, tiles: make([]paintTile, nx*ny), workers: workers}
	for ty := 0; ty < ny; ty++ {
		for tx := 0; tx < nx; tx++ {
			c.tiles[ty*nx+tx].clip = image.Rect(tx*size, ty*size, min(w, (tx+1)*size), min(h, (ty+1)*size))
		}
	}
	for _, op := range ops {
		if op.Mask == nil || op.Opacity == 0 {
			continue
		}
		alpha := op.Mask.Alpha
		if op.Opacity != 255 {
			a := make([]uint8, len(alpha))
			for i, v := range alpha {
				a[i] = uint8(div255(uint32(v) * uint32(op.Opacity)))
			}
			alpha = a
			c.scaled = append(c.scaled, a)
		}
		for _, r := range op.Mask.Strips {
			y := op.Y + int(r.Y)
			if y < 0 || y >= h {
				continue
			}
			sx := op.X + int(r.X)
			lo, hi := max(0, sx), min(w, sx+int(r.Length))
			if lo >= hi {
				continue
			}
			c.original += int64(hi - lo)
			for tx := lo / size; tx <= (hi-1)/size; tx++ {
				t := &c.tiles[(y/size)*nx+tx]
				l, rr := max(lo, t.clip.Min.X), min(hi, t.clip.Max.X)
				span := drawSpan{y: y, lo: l, hi: rr, color: op.Color, opacity: op.Opacity}
				if r.Offset >= 0 {
					off := int(r.Offset) + l - sx
					span.alpha = alpha[off : off+rr-l]
					span.opacity = 255
				}
				t.spans = append(t.spans, span)
			}
		}
	}
	var occlusion []uint64
	if cull {
		occlusion = make([]uint64, ((size+63)/64)*size)
	}
	for i := range c.tiles {
		t := &c.tiles[i]
		if cull {
			c.cullTile(t, occlusion)
		}
		groupByRow(t)
		for _, s := range t.spans {
			n := int64(s.hi - s.lo)
			c.surviving += n
			t.cost += n + 24
		}
		c.spanCount += int64(len(t.spans))
		c.ordered = append(c.ordered, i)
	}
	// Schedule heavy tiles first; a shared atomic cursor balances actual workers
	// without a channel operation per tile. Tile order is not painter order.
	slices.SortFunc(c.ordered, func(a, b int) int { return cmp.Compare(c.tiles[b].cost, c.tiles[a].cost) })
	c.workers = min(workers, len(c.tiles))
	if c.workers > 1 {
		c.work = make(chan struct{}, c.workers-1)
		c.done = make(chan struct{}, c.workers-1)
		work, done := c.work, c.done
		for i := 1; i < c.workers; i++ {
			c.wg.Add(1)
			go func() {
				defer c.wg.Done()
				for range work {
					c.paintTiles()
					done <- struct{}{}
				}
			}()
		}
	}
	return c, nil
}
func (c *TileComposer) cullTile(t *paintTile, workspace []uint64) {
	words := (t.clip.Dx() + 63) / 64
	occluded := workspace[:words*t.clip.Dy()]
	clear(occluded)
	spans := make([]drawSpan, 0, len(t.spans))
	for i := len(t.spans) - 1; i >= 0; i-- {
		s := t.spans[i]
		lo, hi := s.lo-t.clip.Min.X, s.hi-t.clip.Min.X
		covered := occluded[(s.y-t.clip.Min.Y)*words : (s.y-t.clip.Min.Y+1)*words]
		currLo, currHi := -1, -1
		emit := func(l, h int) {
			if l >= h {
				return
			}
			l += t.clip.Min.X
			h += t.clip.Min.X
			v := s
			v.lo, v.hi = l, h
			if s.alpha != nil {
				v.alpha = s.alpha[l-s.lo : h-s.lo]
			}
			spans = append(spans, v)
		}
		for wi := lo / 64; wi <= (hi-1)/64; wi++ {
			base := wi * 64
			wordMask := rangeBits(max(0, lo-base), min(64, hi-base))
			visible := wordMask &^ covered[wi]
			for visible != 0 {
				start := bits.TrailingZeros64(visible)
				end := min(64, start+bits.TrailingZeros64(^(visible>>start)))
				l, h := base+start, base+end
				if currHi == l {
					currHi = h
				} else {
					emit(currLo, currHi)
					currLo, currHi = l, h
				}
				visible &^= rangeBits(start, end)
			}
			if s.alpha == nil && s.opacity == 255 {
				covered[wi] |= wordMask
			}
		}
		emit(currLo, currHi)
	}
	slices.Reverse(spans)
	t.spans = spans
}

// Close waits for persistent worker lifetime to finish.
func (c *TileComposer) Close() {
	if c.work != nil {
		close(c.work)
		c.wg.Wait()
		c.work = nil
	}
}

// Work reports surviving contributions, uncullled contributions, and compiled spans.
func (c *TileComposer) Work() (surviving, original, spans int64) {
	return c.surviving, c.original, c.spanCount
}
func (c *TileComposer) paintTiles() {
	f := c.frame
	for {
		i := int(c.next.Add(1)) - 1
		if i >= len(c.ordered) {
			return
		}
		t := &c.tiles[c.ordered[i]]
		for y := t.clip.Min.Y; y < t.clip.Max.Y; y++ {
			fillMode(f.Pixels[y*f.W+t.clip.Min.X:y*f.W+t.clip.Max.X], c.background, c.mode)
		}
		for _, s := range t.spans {
			dst := f.Pixels[s.y*f.W+s.lo : s.y*f.W+s.hi]
			if s.alpha == nil {
				if s.opacity == 255 {
					fillMode(dst, s.color, c.mode)
				} else {
					BlendUniform(dst, s.color, s.opacity, c.mode)
				}
			} else if len(dst) < 16 {
				for i, a := range s.alpha {
					dst[i] = blend(dst[i], s.color, a)
				}
			} else {
				BlendCoverage(dst, s.alpha, s.color, 255, c.mode)
			}
		}
	}
}

// Render paints the exact ordered tile jobs and waits for every worker.
func (c *TileComposer) Render(f *Surface, bg uint32, m SIMDMode) error {
	if f.W != c.w || f.H != c.h || (c.workers > 1 && c.work == nil) {
		return fmt.Errorf("tile target unavailable")
	}
	c.frame = f
	c.background = bg
	c.mode = m
	c.next.Store(0)
	if c.workers > 1 {
		for i := 1; i < c.workers; i++ {
			c.work <- struct{}{}
		}
		c.paintTiles()
		for i := 1; i < c.workers; i++ {
			<-c.done
		}
	} else {
		c.paintTiles()
	}
	c.frame = nil
	return nil
}

// Row order is irrelevant across disjoint pixels. Stable counting sort preserves
// the exact painter order inside each scanline.
func groupByRow(t *paintTile) {
	if len(t.spans) < 2 {
		return
	}
	counts := make([]int, t.clip.Dy())
	for _, s := range t.spans {
		counts[s.y-t.clip.Min.Y]++
	}
	offset := 0
	for i, n := range counts {
		counts[i], offset = offset, offset+n
	}
	ordered := make([]drawSpan, len(t.spans))
	for _, s := range t.spans {
		row := s.y - t.clip.Min.Y
		ordered[counts[row]] = s
		counts[row]++
	}
	t.spans = ordered
}
