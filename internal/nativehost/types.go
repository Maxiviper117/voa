// Package nativehost defines the shared app render/event boundary. It does
// not import a native backend, own application state, or paint UI.
package nativehost

import "time"

// Renderer selects a startup policy for a retained atlas.
type Renderer uint8

const (
	// Auto tries native GPU rendering before software.
	Auto Renderer = iota
	// CPU uses the retained native Voa rasterizer.
	CPU
	// GPU requires a qualified hardware device on the selected backend.
	GPU
)

// AtlasStats records cache activity, uploads, geometry and timing for an atlas frame.
type AtlasStats struct {
	Deferred                                                                            bool
	NewGlyphs, NewIcons, CacheHits, ShapeMisses, UploadBytes, Quads, GeometryCalls      int
	CPUAtlasBytes, PresentationBytes, DirtyPixels, DirtyTiles, DirectRects, FullRepaint int
	GeometryUploadBytes, DynamicGeometryBytes, StagingBytes                             int
	Layout, Prepare, Submit                                                             time.Duration
	RasterQueue, RasterEnd, TextureUpload, SDLDraw, SDLFlush, Present                   time.Duration
	TileDamage, TileReplay, TileJoin, TileCopy                                          time.Duration
}

// FrameStats records drawing costs and transferred bytes for a frame.
type FrameStats struct {
	Layout, Paint, Upload, Present time.Duration
	Bytes                          int
	Nodes                          int
}

// NativeInput carries an event from the native loop to the renderer for targeting.
type NativeInput struct {
	Kind int
	X, Y float64
	Key  int
	Text string
}
