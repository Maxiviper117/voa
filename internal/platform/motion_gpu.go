//go:build !android && !nativeonly && sdl3gpu && (linux || (windows && amd64))

package platform

/*
#include "motion_gpu.h"
*/
import "C"

import (
	_ "embed"
	"fmt"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"math"

	"unsafe"
)

//go:embed shaders/vertex.dxil
var vertexDXIL []byte

//go:embed shaders/fragment.dxil
var fragmentDXIL []byte

//go:embed shaders/vertex.spv
var vertexSPV []byte

//go:embed shaders/fragment.spv
var fragmentSPV []byte

type motionGPU struct {
	handle       *C.MotionGPU
	dirty, valid bool
	nodes        []*Node
	draws        []C.MotionDraw
	layers       []int
}

func (g *motionGPU) enabled(w *Window) bool {
	return g.handle != nil || (w.r != nil && C.SDL_GetGPURendererDevice(w.r) != nil)
}
func (g *motionGPU) resize(w *Window, width, height int) error {
	if g.handle == nil {
		return fmt.Errorf("missing GPU motion pipeline")
	}
	if !C.motion_resize(w.r, g.handle, C.int(width), C.int(height)) {
		return sdlError("resize GPU motion target")
	}
	g.invalidate()
	return nil
}
func (g *motionGPU) invalidate() { g.valid = false; g.nodes = nil }
func (g *motionGPU) close()      { C.motion_close(g.handle); *g = motionGPU{} }
func (g *motionGPU) matches(poses []LayerPose) bool {
	if !g.valid || len(poses) != len(g.nodes) {
		return false
	}
	for i, p := range poses {
		if p.Node != g.nodes[i] {
			return false
		}
	}
	return true
}

func (g *motionGPU) open(w *Window) error {
	formats := C.SDL_GetGPUShaderFormats(C.SDL_GetGPURendererDevice(w.r))
	format := C.SDL_GPUShaderFormat(C.SDL_GPU_SHADERFORMAT_DXIL)
	vs, fs := vertexDXIL, fragmentDXIL
	if formats&C.SDL_GPU_SHADERFORMAT_SPIRV != 0 {
		format = C.SDL_GPU_SHADERFORMAT_SPIRV
		vs, fs = vertexSPV, fragmentSPV
	} else if formats&format == 0 {
		return fmt.Errorf("motion requires DXIL or SPIR-V")
	}
	g.handle = C.motion_open(w.r, C.int(w.Width), C.int(w.Height), format, (*C.Uint8)(unsafe.Pointer(&vs[0])), C.size_t(len(vs)), (*C.Uint8)(unsafe.Pointer(&fs[0])), C.size_t(len(fs)))
	if g.handle == nil {
		return sdlError("motion pipeline")
	}
	return nil
}

// Expand indices only when the prepared scene or moving layer order changes.
// Each pair of draws preserves the solid-before-glyph ordering of MotionFrame.
func (a *AtlasRenderer) uploadMotion(poses []LayerPose, solids, text []vertexSpan) error {
	g := &a.gpu
	g.invalidate()
	g.draws = g.draws[:0]
	g.layers = g.layers[:0]
	vertices := make([]rendergeo.Vertex, 0, len(a.solidIndices)+len(a.texturedIndices))
	add := func(layer int, src []rendergeo.Vertex, indices []rendergeo.Index, texture C.float) {
		if len(indices) == 0 {
			return
		}
		draw := C.MotionDraw{first: C.Uint32(len(vertices)), count: C.Uint32(len(indices))}
		draw.pose[7] = texture
		draw.pose[8] = 2 / C.float(a.w.Width)
		draw.pose[9] = -2 / C.float(a.w.Height)
		g.draws = append(g.draws, draw)
		g.layers = append(g.layers, layer)
		for _, i := range indices {
			vertices = append(vertices, src[i])
		}
	}
	add(-1, a.solid, staticIndices(a.solidIndices, solids), 0)
	add(-1, a.textured, staticIndices(a.texturedIndices, text), 1)
	for i, p := range poses {
		g.nodes = append(g.nodes, p.Node)
		r, t := solids[i], text[i]
		add(i, a.solid, a.solidIndices[r.IndexStart:r.IndexEnd], 0)
		add(i, a.textured, a.texturedIndices[t.IndexStart:t.IndexEnd], 1)
	}
	bytes := uint64(len(vertices)) * uint64(goVertexSize)
	if bytes > math.MaxUint32 {
		return fmt.Errorf("motion geometry exceeds GPU buffer size")
	}
	if bytes > 0 && !bool(C.motion_upload(g.handle, nativeVertices(vertices), C.Uint32(bytes))) {
		return sdlError("motion upload")
	}
	g.valid = true
	return nil
}

func (a *AtlasRenderer) drawGPU(poses []LayerPose, solids, text []vertexSpan, st *AtlasStats, start motionClock) error {
	g := &a.gpu
	if g.handle == nil {
		if err := g.open(a.w); err != nil {
			return err
		}
	}
	if g.dirty {
		if !bool(C.motion_sync(a.w.r, g.handle)) {
			return sdlError("motion atlas sync")
		}
		g.dirty = false
	}
	if !g.matches(poses) {
		if err := a.uploadMotion(poses, solids, text); err != nil {
			return err
		}
	}
	for i, layer := range g.layers {
		u := &g.draws[i].pose
		if layer < 0 {
			u[4], u[6] = 1, 1
			continue
		}
		p := poses[layer]
		b := p.Node.Bounds
		sn, cs := math.Sincos(p.Angle)
		u[0], u[1] = C.float(b.X+b.W/2), C.float(b.Y+b.H/2)
		u[2], u[3] = C.float(p.X), C.float(p.Y)
		u[4], u[5] = C.float(cs*p.Scale), C.float(sn*p.Scale)
		u[6] = C.float(max(0, min(1, p.Opacity)))
	}
	st.Prepare = start.elapsed()
	st.GeometryCalls = len(g.draws)
	if !bool(C.motion_draw(g.handle, a.w.r, a.tex, unsafe.SliceData(g.draws), C.int(len(g.draws)))) {
		return sdlError("motion GPU draw")
	}
	return nil
}
