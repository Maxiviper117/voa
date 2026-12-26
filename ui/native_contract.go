package ui

import (
	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/rendergeo"
)

// Renderer selects the backend for a retained window.
type Renderer = nativehost.Renderer

const (
	// Auto prefers a supported hardware GPU and permits software recovery.
	Auto = nativehost.Auto
	// CPU selects the Voa-owned retained software rasterizer.
	CPU = nativehost.CPU
	// GPU requires hardware rendering and never falls back.
	GPU = nativehost.GPU
)

// AtlasStats summarizes cache activity and geometry submitted for a frame.
type AtlasStats = nativehost.AtlasStats

// FrameStats summarizes layout, painting and presentation costs.
type FrameStats = nativehost.FrameStats

// LayerPose defines the transform and opacity of a prepared layer.
type LayerPose = rendergeo.LayerPose

// NativeInput describes native input before it maps to a scene action.
type NativeInput = nativehost.NativeInput
