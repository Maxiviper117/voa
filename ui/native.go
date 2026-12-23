//go:build linux || (windows && amd64)

package ui

import "github.com/Maxiviper117/voa/internal/platform"

type Window = platform.Window
type AtlasRenderer = platform.AtlasRenderer
type AtlasStats = platform.AtlasStats
type FrameStats = platform.FrameStats
type LayerPose = platform.LayerPose
type NativeInput = platform.NativeInput

func Open(title string, width, height int) (*Window, error) {
	return platform.Open(title, width, height)
}
func OpenBackend(title string, width, height int, accelerated bool) (*Window, error) {
	return platform.OpenBackend(title, width, height, accelerated)
}
func NewAtlasRenderer(w *Window) (*AtlasRenderer, error) { return platform.NewAtlasRenderer(w) }
