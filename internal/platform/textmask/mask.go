// Package textmask contains renderer-independent glyph coverage and placement.
// Font engines provide masks, not application UI painting.
package textmask

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"math"
)

// MaxPixels bounds the size of an individual transferred glyph or icon.
const MaxPixels = 32 << 20

// Dimensions rejects overflow and malformed coverage before allocation.
func Dimensions(w, h int) (int, error) {
	if w < 0 || h < 0 || w > 16384 || h > 16384 || int64(w)*int64(h) > MaxPixels {
		return 0, fmt.Errorf("invalid mask dimensions")
	}
	return w * h, nil
}

// Alpha compiles owned, tightly packed grayscale samples into sparse coverage.
// The caller transfers ownership of pixels and must not modify them afterward.
func Alpha(w, h int, pixels []byte) (*ownraster.Mask, error) {
	n, e := Dimensions(w, h)
	if e != nil || len(pixels) != n {
		return nil, fmt.Errorf("invalid alpha mask")
	}
	if n == 0 {
		return nil, nil
	}
	return ownraster.NewMask(w, h, pixels), nil
}

// ARGB converts Cairo-style packed pixels to coverage. No color information
// leaks into the glyph mask; the compositor selects paint color separately.
func ARGB(w, h int, pixels []uint32) (*ownraster.Mask, error) {
	n, e := Dimensions(w, h)
	if e != nil || len(pixels) != n {
		return nil, fmt.Errorf("invalid ARGB mask")
	}
	a := make([]byte, n)
	for i, p := range pixels {
		a[i] = byte(p >> 24)
	}
	return Alpha(w, h, a)
}

// Placement is shared by native font providers: four horizontal phases,
// integer baselines, or stable whole-pixel cells for monospace labels.
func Placement(x, y float64, mono bool) (ix, iy int, phase uint8) {
	q := math.Floor(x*4+.5) / 4
	ix = int(math.Floor(q))
	phase = uint8(math.Round((q - float64(ix)) * 4))
	if mono {
		ix = int(math.Floor(x + .5))
		phase = 0
	}
	return ix, int(math.Floor(y + .5)), phase
}
