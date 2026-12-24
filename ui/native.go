//go:build linux || (windows && amd64)

package ui

import "github.com/Maxiviper117/voa/internal/platform"

// Renderer selects the backend for a retained window.
type Renderer = platform.Renderer

const (
	// Auto prefers a supported hardware GPU and allows software recovery.
	Auto = platform.Auto
	// CPU selects the Voa-owned retained software rasterizer.
	CPU = platform.CPU
	// GPU requires hardware rendering and never falls back.
	GPU = platform.GPU
)

// OpenRenderer opens a retained window and atlas. Close the atlas before the window.
func OpenRenderer(title string, width, height int, renderer Renderer) (*Window, *AtlasRenderer, error) {
	return platform.OpenRenderer(title, width, height, renderer)
}

// Window owns a native drawing surface and its event queue.
type Window = platform.Window

// AtlasRenderer draws retained views using cached glyphs and icons.
type AtlasRenderer = platform.AtlasRenderer

// AtlasStats summarizes cache activity and geometry submitted for an atlas frame.
type AtlasStats = platform.AtlasStats

// FrameStats summarizes layout, painting and presentation costs for a frame.
type FrameStats = platform.FrameStats

// LayerPose defines the transform and opacity of a prepared layer.
type LayerPose = platform.LayerPose

// NativeInput describes an input event before it is mapped to a scene action.
type NativeInput = platform.NativeInput

// Open creates a software-rendered window on the calling OS thread.
func Open(title string, width, height int) (*Window, error) {
	return platform.Open(title, width, height)
}

// OpenBackend opens a window with the requested acceleration preference on the calling OS thread.
func OpenBackend(title string, width, height int, accelerated bool) (*Window, error) {
	return platform.OpenBackend(title, width, height, accelerated)
}

// NewAtlasRenderer creates an atlas for the window. Close it before closing the window.
func NewAtlasRenderer(w *Window) (*AtlasRenderer, error) { return platform.NewAtlasRenderer(w) }
