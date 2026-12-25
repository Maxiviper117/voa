// Package display holds portable physical, native and semantic coordinate
// metrics for every platform host.
package display

import (
	"math"

	"github.com/Maxiviper117/voa/internal/scene"
)

// Metrics separates native event units, real framebuffer pixels and
// semantic UI units (logical DIPs). Scale is pixels per DIP; DPI and pixel
// density are not interchangeable, especially on Windows SDL3.
type Metrics struct {
	NativeWidth, NativeHeight int
	PixelWidth, PixelHeight   int
	Scale                     float64
}

// NewMetrics uses the OS content scale when available. For SDL2's
// coordinate-scaled window, use the observed pixel density instead of guessing
// based on a monitor's physical reported DPI. Round only that inferred scale
// to 1/64 to avoid atlas churn from a one-pixel resize rounding difference.
func NewMetrics(nativeW, nativeH, pixelW, pixelH int, scale float64) Metrics {
	nativeW, nativeH = max(1, nativeW), max(1, nativeH)
	pixelW, pixelH = max(1, pixelW), max(1, pixelH)
	if !ValidScale(scale) {
		scale = math.Round((float64(pixelW)/float64(nativeW)+float64(pixelH)/float64(nativeH))*32) / 64
		if !ValidScale(scale) {
			scale = 1
		}
	}
	return Metrics{nativeW, nativeH, pixelW, pixelH, scale}
}

// ValidScale bounds an OS-reported pixel-per-DIP density.
func ValidScale(v float64) bool { return v >= .5 && v <= 8 }

// LogicalSize returns the logical viewport, rounding to the closest DIP for
// compatibility with integer scene dimensions.
func (m Metrics) LogicalSize() (int, int) {
	return int(math.Round(float64(m.PixelWidth) / m.Scale)), int(math.Round(float64(m.PixelHeight) / m.Scale))
}

// NativeSizeForLogical converts a logical size request to native window units.
func (m Metrics) NativeSizeForLogical(w, h int) (int, int) {
	x, y := m.LogicalToNative(float64(w), float64(h))
	return max(1, int(math.Round(x))), max(1, int(math.Round(y)))
}

// NativeToLogical converts native pointer coordinates into UI coordinates.
func (m Metrics) NativeToLogical(x, y float64) (float64, float64) {
	return x * float64(m.PixelWidth) / float64(m.NativeWidth) / m.Scale, y * float64(m.PixelHeight) / float64(m.NativeHeight) / m.Scale
}

// LogicalToNative maps a logical position back to native event units.
func (m Metrics) LogicalToNative(x, y float64) (float64, float64) {
	return x * m.Scale * float64(m.NativeWidth) / float64(m.PixelWidth), y * m.Scale * float64(m.NativeHeight) / float64(m.PixelHeight)
}

// LogicalRect converts a physical render rectangle to the logical coordinate space.
func (m Metrics) LogicalRect(r scene.Rect) scene.Rect { return scaleRect(r, 1/m.Scale) }

func scaleRect(r scene.Rect, s float64) scene.Rect {
	return scene.Rect{X: r.X * s, Y: r.Y * s, W: r.W * s, H: r.H * s}
}
