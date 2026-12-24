package ownraster

import (
	"fmt"
	"image"
	"math/bits"
	"sync"
)

// DrawOp is an immutable positioned coverage mask and its paint.
type DrawOp struct {
	Mask    *StripMask
	X, Y    int
	Color   uint32
	Opacity uint8
}
type drawSpan struct {
	y, lo, hi int
	color     uint32
	opacity   uint8
	alpha     []uint8
}
type band struct {
	clip  image.Rectangle
	ops   []DrawOp
	spans []drawSpan
}

// Composer is an experimental retained CPU canvas with disjoint horizontal
// bands. It bins each operation once, never reorders translucent paints, and
// can remove completely occluded pixels from an immutable display list.
type Composer struct {
	w, h       int
	bands      []band
	cull       bool
	workers    int
	frame      *Surface
	mode       SIMDMode
	background uint32
	work       chan int
	done       chan struct{}
	wg         sync.WaitGroup
	// Pixels is logical presented coverage, not physical memory traffic.
	pixels, original int64
}

// NewComposer constructs a retained band plan; no window or renderer dependency.
func NewComposer(w, h, workers int, ops []DrawOp, cull bool) (*Composer, error) {
	if w <= 0 || h <= 0 || workers < 1 {
		return nil, fmt.Errorf("invalid compositor dimensions")
	}
	workers = min(workers, h)
	r := &Composer{w: w, h: h, workers: workers, cull: cull, bands: make([]band, workers)}
	for i := range r.bands {
		b := &r.bands[i]
		b.clip = image.Rect(0, i*h/workers, w, (i+1)*h/workers)
		for _, op := range ops {
			if op.Mask == nil || op.Opacity == 0 {
				continue
			}
			if image.Rect(op.X, op.Y, op.X+op.Mask.Bounds.Dx(), op.Y+op.Mask.Bounds.Dy()).Overlaps(b.clip) {
				b.ops = append(b.ops, op)
			}
		}
		if cull {
			r.prepareBand(b)
		} else {
			for _, op := range b.ops {
				for _, s := range op.Mask.Strips {
					yy := op.Y + int(s.Y)
					lo, hi := max(0, op.X+int(s.X)), min(w, op.X+int(s.X+s.Length))
					if yy >= b.clip.Min.Y && yy < b.clip.Max.Y && lo < hi {
						r.original += int64(hi - lo)
					}
				}
			}
		}
	}
	if !cull {
		r.pixels = r.original
	}
	if workers > 1 {
		r.work = make(chan int, workers-1)
		r.done = make(chan struct{}, workers-1)
		work, done := r.work, r.done
		for i := 1; i < workers; i++ {
			r.wg.Add(1)
			go func() {
				defer r.wg.Done()
				for i := range work {
					r.paintBand(i)
					done <- struct{}{}
				}
			}()
		}
	}
	return r, nil
}

// Close joins persistent workers before releasing the retained plan.
func (r *Composer) Close() {
	if r.work != nil {
		close(r.work)
		r.wg.Wait()
		r.work = nil
	}
}

// CoverageWork reports surviving and original pixel contributions, allowing a
// measurable occlusion test without a misleading triangle/drawcall proxy.
func (r *Composer) CoverageWork() (surviving, original int64) { return r.pixels, r.original }
func rangeBits(lo, hi int) uint64 {
	if lo >= hi {
		return 0
	}
	if hi == 64 {
		return ^uint64(0) << lo
	}
	return (uint64(1)<<hi - 1) & (^uint64(0) << lo)
}

// prepareBand walks back to front, marks only full source-alpha coverage, and
// stores visible fragments in reverse painter order. Partial coverage never
// occludes an underlying contribution. Bitset spans are merged across words.
func (r *Composer) prepareBand(b *band) {
	words := (r.w + 63) / 64
	occluded := make([]uint64, words*b.clip.Dy())
	for i := len(b.ops) - 1; i >= 0; i-- {
		op := b.ops[i]
		for _, s := range op.Mask.Strips {
			y := op.Y + int(s.Y)
			if y < b.clip.Min.Y || y >= b.clip.Max.Y {
				continue
			}
			sx := op.X + int(s.X)
			lo, hi := max(sx, b.clip.Min.X), min(sx+int(s.Length), b.clip.Max.X)
			if lo >= hi {
				continue
			}
			r.original += int64(hi - lo)
			covered := occluded[(y-b.clip.Min.Y)*words : (y-b.clip.Min.Y+1)*words]
			currLo, currHi := -1, -1
			emit := func(l, h int) {
				if l >= h {
					return
				}
				var alpha []uint8
				if s.Offset >= 0 {
					off := int(s.Offset) + l - sx
					alpha = op.Mask.Alpha[off : off+h-l]
				}
				b.spans = append(b.spans, drawSpan{y, l, h, op.Color, op.Opacity, alpha})
				r.pixels += int64(h - l)
			}
			for wi := lo / 64; wi <= (hi-1)/64; wi++ {
				base := wi * 64
				wordMask := rangeBits(max(0, lo-base), min(64, hi-base))
				visible := wordMask &^ covered[wi]
				for visible != 0 {
					start := bits.TrailingZeros64(visible)
					length := bits.TrailingZeros64(^(visible >> start))
					end := min(64, start+length)
					l, h := base+start, base+end
					if currHi == l {
						currHi = h
					} else {
						emit(currLo, currHi)
						currLo, currHi = l, h
					}
					visible &^= rangeBits(start, end)
				}
				if s.Offset < 0 && op.Opacity == 255 {
					covered[wi] |= wordMask
				}
			}
			emit(currLo, currHi)
		}
	}
	b.ops = nil
}
func (r *Composer) paintBand(i int) {
	f := r.frame
	b := &r.bands[i]
	fillSpan(f.Pixels[b.clip.Min.Y*f.W:b.clip.Max.Y*f.W], r.background)
	if !r.cull {
		for _, op := range b.ops {
			f.PaintStrips(op.X, op.Y, op.Mask, op.Color, op.Opacity, b.clip, r.mode)
		}
	} else {
		for j := len(b.spans) - 1; j >= 0; j-- {
			v := b.spans[j]
			dst := f.Pixels[v.y*f.W+v.lo : v.y*f.W+v.hi]
			if v.alpha == nil {
				BlendUniform(dst, v.color, v.opacity, r.mode)
			} else {
				BlendCoverage(dst, v.alpha, v.color, v.opacity, r.mode)
			}
		}
	}
}

// Render paints every pixel; workers hold disjoint slices and join before return.
func (r *Composer) Render(frame *Surface, bg uint32, mode SIMDMode) error {
	if frame.W != r.w || frame.H != r.h {
		return fmt.Errorf("compositor frame dimensions")
	}
	r.frame = frame
	r.background = bg
	r.mode = mode
	if r.workers > 1 {
		for i := 1; i < r.workers; i++ {
			r.work <- i
		}
		r.paintBand(0)
		for i := 1; i < r.workers; i++ {
			<-r.done
		}
	} else {
		r.paintBand(0)
	}
	r.frame = nil
	return nil
}
