//go:build !android && (nativeonly || (!sdl3gpu && (linux || (windows && amd64))))

package platform

func (*motionGPU) open(*Window) error { panic("GPU not compiled") }

type motionGPU struct{ dirty bool }

func (*motionGPU) enabled(*Window) bool           { return false }
func (*motionGPU) resize(*Window, int, int) error { panic("GPU not compiled") }
func (*motionGPU) invalidate()                    {}
func (*motionGPU) close()                         {}
func (*AtlasRenderer) drawGPU([]LayerPose, []vertexSpan, []vertexSpan, *AtlasStats, motionClock) error {
	panic("SDL3 GPU disabled")
}
