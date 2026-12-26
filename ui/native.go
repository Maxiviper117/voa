//go:build !android && (linux || (windows && amd64))

package ui

import "github.com/Maxiviper117/voa/internal/platform"

// OpenRenderer opens a retained window and atlas. Close the atlas before the window.
func OpenRenderer(title string, width, height int, renderer Renderer) (*Window, *AtlasRenderer, error) {
	return platform.OpenRenderer(title, width, height, renderer)
}

// Window owns a native drawing surface and its event queue.
type Window = platform.Window

// AtlasRenderer draws retained views using cached glyphs and icons.
type AtlasRenderer = platform.AtlasRenderer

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
