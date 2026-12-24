//go:build !linux || !cgo

package gpuraster

// GlyphColorGPU is unavailable on platforms without the experimental GL probe.
type GlyphColorGPU struct{ Renderer string }

// OpenGlyphColorGPU reports that native color conformance is unavailable.
func OpenGlyphColorGPU(w, h int) (*GlyphColorGPU, error) { return nil, ErrUnavailable }

// Render is unavailable on this platform.
func (g *GlyphColorGPU) Render([]GlyphBlendSample) error { return ErrUnavailable }

// Readback is unavailable on this platform.
func (g *GlyphColorGPU) Readback([]uint32) error { return ErrUnavailable }

// Close is a no-op for the unallocated target.
func (g *GlyphColorGPU) Close() error { return nil }
