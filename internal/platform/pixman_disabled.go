//go:build (!pixman || !linux || sdl3gpu) && (linux || (windows && amd64))

package platform

import "unsafe"

type pixmanBackend struct{}

func (*pixmanBackend) open(int, int) error                       { return nil }
func (*pixmanBackend) close()                                    {}
func (*pixmanBackend) upload(int, int, int, int, unsafe.Pointer) {}
func (*pixmanBackend) enabled() bool                             { return false }
func (*AtlasRenderer) drawPixman([]LayerPose, []vertexSpan, []vertexSpan, *AtlasStats, motionClock) error {
	panic("Pixman disabled")
}
