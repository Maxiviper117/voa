//go:build !linux || !cgo

package gpuraster

import "github.com/Maxiviper117/voa/internal/ownraster"

// GPU is the unavailable compute backend on this platform.
type GPU struct{ Renderer, Version string }

// Open reports unsupported platforms; callers keep the CPU fallback.
func Open(w, h, maxEdges int) (*GPU, error) { return nil, ErrUnavailable }

// Render reports unsupported platforms.
func (*GPU) Render([]ownraster.CurveDraw, uint32) (Stats, error) { return Stats{}, ErrUnavailable }

// Readback reports unsupported platforms.
func (*GPU) Readback([]uint32) error { return ErrUnavailable }

// Texture returns zero without a supported backend.
func (*GPU) Texture() uint32 { return 0 }

// Close has no resources on unsupported platforms.
func (*GPU) Close() error { return nil }

func (*GPU) owner() bool { return false }
