//go:build !android && (linux || (windows && amd64))

package platform

/*
#include "native.h"
*/
import "C"

import (
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"unsafe"
)

const (
	goVertexSize  = unsafe.Sizeof(rendergeo.Vertex{})
	cVertexSize   = unsafe.Sizeof(C.GPUVertex{})
	goVertexAlign = unsafe.Alignof(rendergeo.Vertex{})
	cVertexAlign  = unsafe.Alignof(C.GPUVertex{})
	goPointSize   = unsafe.Sizeof(rendergeo.Point{})
	cPointSize    = unsafe.Sizeof(C.FPoint{})
	goColorSize   = unsafe.Sizeof(rendergeo.Color{})
	cColorSize    = unsafe.Sizeof(C.VertexColor{})
	goIndexSize   = unsafe.Sizeof(rendergeo.Index(0))
	cIndexSize    = unsafe.Sizeof(C.int(0))
)

// Both subtraction directions make any mismatch a build error.
var (
	_ [goVertexSize - cVertexSize]byte
	_ [cVertexSize - goVertexSize]byte
	_ [goVertexAlign - cVertexAlign]byte
	_ [cVertexAlign - goVertexAlign]byte
	_ [goPointSize - cPointSize]byte
	_ [cPointSize - goPointSize]byte
	_ [goColorSize - cColorSize]byte
	_ [cColorSize - goColorSize]byte
	_ [goIndexSize - cIndexSize]byte
	_ [cIndexSize - goIndexSize]byte
	_ [unsafe.Alignof(rendergeo.Index(0)) - unsafe.Alignof(C.int(0))]byte
	_ [unsafe.Alignof(C.int(0)) - unsafe.Alignof(rendergeo.Index(0))]byte
	_ [unsafe.Offsetof(rendergeo.Vertex{}.Position) - unsafe.Offsetof(C.GPUVertex{}.position)]byte
	_ [unsafe.Offsetof(C.GPUVertex{}.position) - unsafe.Offsetof(rendergeo.Vertex{}.Position)]byte
	_ [unsafe.Offsetof(rendergeo.Vertex{}.Color) - unsafe.Offsetof(C.GPUVertex{}.color)]byte
	_ [unsafe.Offsetof(C.GPUVertex{}.color) - unsafe.Offsetof(rendergeo.Vertex{}.Color)]byte
	_ [unsafe.Offsetof(rendergeo.Vertex{}.TexCoord) - unsafe.Offsetof(C.GPUVertex{}.tex_coord)]byte
	_ [unsafe.Offsetof(C.GPUVertex{}.tex_coord) - unsafe.Offsetof(rendergeo.Vertex{}.TexCoord)]byte
	_ [unsafe.Offsetof(rendergeo.Point{}.X) - unsafe.Offsetof(C.FPoint{}.x)]byte
	_ [unsafe.Offsetof(C.FPoint{}.x) - unsafe.Offsetof(rendergeo.Point{}.X)]byte
	_ [unsafe.Offsetof(rendergeo.Point{}.Y) - unsafe.Offsetof(C.FPoint{}.y)]byte
	_ [unsafe.Offsetof(C.FPoint{}.y) - unsafe.Offsetof(rendergeo.Point{}.Y)]byte
	_ [unsafe.Offsetof(rendergeo.Color{}.R) - unsafe.Offsetof(C.VertexColor{}.r)]byte
	_ [unsafe.Offsetof(C.VertexColor{}.r) - unsafe.Offsetof(rendergeo.Color{}.R)]byte
	_ [unsafe.Offsetof(rendergeo.Color{}.G) - unsafe.Offsetof(C.VertexColor{}.g)]byte
	_ [unsafe.Offsetof(C.VertexColor{}.g) - unsafe.Offsetof(rendergeo.Color{}.G)]byte
	_ [unsafe.Offsetof(rendergeo.Color{}.B) - unsafe.Offsetof(C.VertexColor{}.b)]byte
	_ [unsafe.Offsetof(C.VertexColor{}.b) - unsafe.Offsetof(rendergeo.Color{}.B)]byte
	_ [unsafe.Offsetof(rendergeo.Color{}.A) - unsafe.Offsetof(C.VertexColor{}.a)]byte
	_ [unsafe.Offsetof(C.VertexColor{}.a) - unsafe.Offsetof(rendergeo.Color{}.A)]byte
	_ [rendergeo.ChannelMax - C.channelMax]byte
	_ [C.channelMax - rendergeo.ChannelMax]byte
)

// These views are borrowed only for the duration of a synchronous native
// upload/draw call. Vertex and Index contain no Go pointers.
func nativeVertices(vertices []rendergeo.Vertex) *C.GPUVertex {
	return (*C.GPUVertex)(unsafe.Pointer(unsafe.SliceData(vertices)))
}
func nativeIndices(indices []rendergeo.Index) *C.int {
	return (*C.int)(unsafe.Pointer(unsafe.SliceData(indices)))
}

// geometryABIProbe reads the actual C view of a few values without changing
// ownership or allocating. It is used by the ABI acceptance fixture.
func geometryABIProbe(vertices []rendergeo.Vertex, indices []rendergeo.Index) bool {
	if len(vertices) != 2 || len(indices) != 2 {
		return false
	}
	cv := unsafe.Slice(nativeVertices(vertices), len(vertices))
	ci := unsafe.Slice(nativeIndices(indices), len(indices))
	return unsafe.Pointer(&cv[0]) == unsafe.Pointer(&vertices[0]) &&
		unsafe.Pointer(&ci[0]) == unsafe.Pointer(&indices[0]) &&
		cv[0].position.x == C.float(vertices[0].Position.X) &&
		cv[0].position.y == C.float(vertices[0].Position.Y) &&
		cv[0].tex_coord.x == C.float(vertices[0].TexCoord.X) &&
		cv[0].tex_coord.y == C.float(vertices[0].TexCoord.Y) &&
		cv[0].color.r == C.ColorChannel(vertices[0].Color.R) &&
		cv[0].color.g == C.ColorChannel(vertices[0].Color.G) &&
		cv[0].color.b == C.ColorChannel(vertices[0].Color.B) &&
		cv[0].color.a == C.ColorChannel(vertices[0].Color.A) &&
		cv[1].position.x == C.float(vertices[1].Position.X) &&
		ci[0] == C.int(indices[0]) && ci[1] == C.int(indices[1]) &&
		nativeVertices(nil) == nil && nativeIndices(nil) == nil
}
