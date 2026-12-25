// Package vulkan owns Vulkan WSI and device resources on the native render thread.
package vulkan

// Surface borrows the native OS connection and window until Driver.Close.
// Headless and Validation are explicit verification settings, never automatic fallback.
type Surface struct {
	Connection, Window             uintptr
	Headless, Validation, Readback bool
}

// Vertex is a pixel-space triangle vertex with straight-alpha sRGB color.
type Vertex struct{ X, Y, R, G, B, A, U, V, Mask float32 }

// AtlasSize is the width and height of the R8 coverage atlas.
const AtlasSize = 1024

// Atlas is an immutable coverage snapshot. Advance Revision on any pixel change.
type Atlas struct {
	Pixels   []byte
	Revision uint64
}

// Batch is a contiguous triangle range and a pixel-space clipping rectangle.
type Batch struct{ First, Count, X, Y, Width, Height uint32 }

// Stats records the device, swapchain and actual queue results.
type Stats struct {
	Width, Height, Format, ViewFormat, DeviceType, Generations uint32
	Submitted, Presented, AtlasUploads                         uint64
	ValidationErrors                                           uint32
	Device                                                     string
}
