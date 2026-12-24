//go:build !linux || !cgo

package gpuraster

// GlyphGPU is unavailable on this platform.
type GlyphGPU struct{ Renderer, Version string }

// OpenGlyphGPU reports the unsupported compute backend.
func OpenGlyphGPU(int, int, *GlyphCache) (*GlyphGPU, error) { return nil, ErrUnavailable }

// Render reports unsupported compute.
func (*GlyphGPU) Render([]GlyphDraw, uint32) (GlyphStats, error) { return GlyphStats{}, ErrUnavailable }

// Texture returns zero for the unsupported backend.
func (*GlyphGPU) Texture() uint32 { return 0 }

// Readback reports unsupported compute.
func (*GlyphGPU) Readback([]uint32) error { return ErrUnavailable }

// Close has no native resources.
func (*GlyphGPU) Close() error { return nil }

// RenderLinear reports unsupported compute.
func (*GlyphGPU) RenderLinear([]GlyphDraw, uint32) (GlyphStats, error) {
	return GlyphStats{}, ErrUnavailable
}

// OpenGlyphGPUWithKernel reports the unsupported compute backend.
func OpenGlyphGPUWithKernel(int, int, *GlyphCache, GlyphKernel) (*GlyphGPU, error) {
	return nil, ErrUnavailable
}
