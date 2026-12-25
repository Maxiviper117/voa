// Package cpupresent owns the CPU damage/invalidation contract shared by
// native desktop and portable surface presenters, independently of OS APIs.
package cpupresent

import (
	"errors"
	"fmt"
	"image"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

// ErrDeferred means no source pixels were transferred to a writable target.
// No frame may be published until a later successful submit.
var ErrDeferred = errors.New("CPU presentation deferred")

const (
	// MaxDimension bounds each physical framebuffer axis.
	MaxDimension = 16384
	// MaxPixels bounds a framebuffer to 128 MiB of opaque ARGB.
	MaxPixels = 32 << 20
	// UnknownTransfer requests the validated damage estimate instead of the
	// count of source pixels actually copied by a native rotating buffer.
	UnknownTransfer = -1
)

// ValidDimensions checks the shared physical framebuffer limits without
// overflowing even if the native API gives hostile dimensions.
func ValidDimensions(w, h int) bool {
	return w > 0 && h > 0 && w <= MaxDimension && h <= MaxDimension && int64(w)*int64(h) <= MaxPixels
}

// SubmitFunc must complete all source reads before returning, and returns
// the actual transferred source pixels or UnknownTransfer.
type SubmitFunc func(*ownraster.Surface, []image.Rectangle) (int, error)

// Presentation retains the damage validity for one native drawable lifetime.
// Its caller serializes access on the rendering owner thread.
type Presentation struct {
	valid bool
	w, h  int
	full  [1]image.Rectangle
}

// Invalidate forces the next successful submit to redraw every pixel.
func (p *Presentation) Invalidate() { p.valid = false }

// Valid reports whether a successful presentation exists for the current target.
func (p *Presentation) Valid() bool { return p.valid }

// Submit validates the source and all damage before handing off pixels.
// A newly attached, resized, exposed or failed target demands a full frame.
// An unchanged valid target performs no native call.
func (p *Presentation) Submit(s *ownraster.Surface, dirty []image.Rectangle, transfer SubmitFunc) (int, error) {
	if s == nil || !ValidDimensions(s.W, s.H) || len(s.Pixels) != s.W*s.H || transfer == nil {
		p.Invalidate()
		return 0, fmt.Errorf("invalid CPU surface or target")
	}
	bounds := image.Rect(0, 0, s.W, s.H)
	for _, r := range dirty {
		if r.Empty() || !r.In(bounds) {
			p.Invalidate()
			return 0, fmt.Errorf("invalid CPU damage %v", r)
		}
	}
	if !p.valid || p.w != s.W || p.h != s.H {
		p.full[0] = bounds
		dirty = p.full[:]
	}
	pixels := 0
	for _, r := range dirty {
		pixels += r.Dx() * r.Dy()
	}
	if len(dirty) == 0 {
		return 0, nil
	}
	copied, err := transfer(s, dirty)
	if err != nil {
		p.Invalidate()
		return 0, err
	}
	if copied != UnknownTransfer {
		if copied < 1 || copied > s.W*s.H {
			p.Invalidate()
			return 0, fmt.Errorf("invalid native transfer count")
		}
		pixels = copied
	}
	p.valid = true
	p.w, p.h = s.W, s.H
	return pixels, nil
}
