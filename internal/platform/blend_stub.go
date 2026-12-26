//go:build !android && (nativeonly || !blend2d || !sdl3gpu) && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"unsafe"
)

const hasBlend = false

type blendRenderer struct{}

func (*blendRenderer) enabled() bool     { return false }
func (*blendRenderer) workers() int      { return 0 }
func (*blendRenderer) tiled() bool       { return false }
func (*blendRenderer) verifyTiles() bool { return false }
func (*blendRenderer) enableTiles(bool)  { panic("Blend2D disabled") }
func (*blendRenderer) open(*Window, int) error {
	return fmt.Errorf("Blend2D support requires the blend2d and sdl3gpu build tags")
}
func (*blendRenderer) close()                                          {}
func (*blendRenderer) upload(int, int, int, int, unsafe.Pointer) error { panic("Blend2D disabled") }
func (*blendRenderer) begin() error                                    { panic("Blend2D disabled") }
func (*blendRenderer) draw(bool, []rendergeo.Vertex, []rendergeo.Index) error {
	panic("Blend2D disabled")
}
func (*blendRenderer) finish(*Window, *AtlasStats) error { panic("Blend2D disabled") }
