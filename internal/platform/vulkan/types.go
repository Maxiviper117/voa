// Package vulkan owns Vulkan WSI and device resources on the native render thread.
package vulkan

// SurfaceKind selects an explicit native WSI. Zero retains the OS default
// (Win32 on Windows, XCB on Linux).
type SurfaceKind uint8

const (
	// SurfaceDefault selects the platform's ordinary native surface.
	SurfaceDefault SurfaceKind = iota
	// SurfaceWayland uses VK_KHR_wayland_surface on Linux.
	SurfaceWayland
)

// Surface borrows the native OS connection and window until Driver.Close.
// Headless and Validation are explicit verification settings, never automatic
// fallback. VerifySoftware is restricted to explicit validated Wayland tests.
type Surface struct {
	Connection, Window uintptr
	// PresentHook and PresentContext borrow an owner-thread native hook for
	// staging synchronized child surfaces immediately before WSI present.
	PresentHook, PresentContext    uintptr
	Kind                           SurfaceKind
	VerifySoftware                 bool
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
	// Base is the oldest complete revision represented by Changes.
	// Zero or an incomplete journal requires a full upload.
	Base    uint64
	Changes []AtlasChange
}

// AtlasChange identifies a rectangle written at an immutable atlas revision.
type AtlasChange struct {
	Revision            uint64
	X, Y, Width, Height uint32
}

// Record marks a modified rectangle after its pixels have been written. A
// bounded journal lets each independently pinned frame slot catch up.
func (a *Atlas) Record(revision uint64, x, y, width, height uint32) bool {
	if revision <= a.Revision || width == 0 || height == 0 || x >= AtlasSize || y >= AtlasSize || width > AtlasSize-x || height > AtlasSize-y {
		return false
	}
	if a.Base == 0 {
		a.Base = a.Revision
	}
	if len(a.Changes) == 256 {
		a.Base = a.Changes[0].Revision
		copy(a.Changes, a.Changes[1:])
		a.Changes = a.Changes[:255]
	}
	a.Revision = revision
	a.Changes = append(a.Changes, AtlasChange{revision, x, y, width, height})
	return true
}

// Batch is a contiguous triangle range and a pixel-space clipping rectangle.
type Batch struct{ First, Count, X, Y, Width, Height uint32 }

// Pose transforms a batch in pixel space around a center. CS and SN include scale.
type Pose struct{ CX, CY, CS, SN, X, Y, Opacity float32 }

// IdentityPose returns the untransformed, opaque pose.
func IdentityPose() Pose { return Pose{CS: 1, Opacity: 1} }

// DrawBatch selects a stable or transient vertex buffer and its pose.
type DrawBatch struct {
	Batch
	Dynamic uint32
	Pose    Pose
}

// Stats records the device, swapchain and actual queue results.
type Stats struct {
	Width, Height, Format, ViewFormat, DeviceType, Generations                                uint32
	Submitted, Presented, AtlasUploads, AtlasBytes, GeometryBytes, DynamicBytes, StagingBytes uint64
	ValidationErrors                                                                          uint32
	Device                                                                                    string
}
