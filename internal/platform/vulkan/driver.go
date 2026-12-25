//go:build nativevulkan && (linux || (windows && amd64))

package vulkan

/*
#cgo linux LDFLAGS: -ldl
#include "wsi.h"
*/
import "C"

import (
	"fmt"
	"runtime"
	"unsafe"
)

// Driver owns a Vulkan device and swapchain on one locked OS thread.
type Driver struct{ handle *C.VoaVulkan }

func flag(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

// Open loads the optional Vulkan runtime and selects a presentation-capable device.
func Open(s Surface) (*Driver, error) {
	if s.Kind > SurfaceWayland || s.Headless && s.Kind != SurfaceDefault || s.Kind == SurfaceWayland && runtime.GOOS != "linux" {
		return nil, fmt.Errorf("unsupported Vulkan surface kind")
	}
	if (s.PresentHook == 0) != (s.PresentContext == 0) || s.PresentHook != 0 && s.Kind != SurfaceWayland && !(s.Headless && s.Validation && s.Readback) {
		return nil, fmt.Errorf("native present hook requires Wayland or explicit validated headless fixture")
	}
	if s.VerifySoftware && (s.Kind != SurfaceWayland || !s.Validation || !s.Readback || s.Headless) {
		return nil, fmt.Errorf("software WSI admission requires explicit Wayland validation and readback")
	}
	if !s.Headless && (s.Connection == 0 || s.Window == 0) {
		return nil, fmt.Errorf("native Vulkan handles unavailable")
	}
	var detail [256]C.char
	handle := C.voa_vk_open(C.VoaVulkanSurface{
		connection: C.uintptr_t(s.Connection), window: C.uintptr_t(s.Window), presentHook: C.uintptr_t(s.PresentHook), presentContext: C.uintptr_t(s.PresentContext),
		headless: flag(s.Headless), validation: flag(s.Validation), readback: flag(s.Readback), nativeKind: C.int(s.Kind), verifySoftware: flag(s.VerifySoftware),
	}, &detail[0], C.uint32_t(len(detail)))
	if handle == nil {
		return nil, fmt.Errorf("Vulkan: %s", C.GoString(&detail[0]))
	}
	return &Driver{handle}, nil
}

// Close drains submitted work and releases the device before the host window.
// It returns the final validation-error count, including teardown.
func (d *Driver) Close() uint32 {
	if d.handle != nil {
		errors := uint32(C.voa_vk_close(d.handle))
		d.handle = nil
		return errors
	}
	return 0
}

// Draw presents ordered solid GPU triangles. False with no error means the
// frame was deferred, including zero extent, acquire not ready or resize.
func (d *Driver) Draw(width, height uint32, clear [3]float32, vertices []Vertex, batches []Batch, atlas Atlas, capture bool) (bool, error) {
	draws := make([]DrawBatch, len(batches))
	for i, b := range batches {
		draws[i] = DrawBatch{Batch: b, Pose: IdentityPose()}
	}
	return d.DrawScene(width, height, clear, vertices, 0, nil, draws, atlas, capture)
}

// DrawScene retains immutable geometry per slot for nonzero revisions. Transient
// vertices are uploaded separately and do not invalidate the stable buffer.
func (d *Driver) DrawScene(width, height uint32, clear [3]float32, vertices []Vertex, revision uint64, dynamic []Vertex, batches []DrawBatch, atlas Atlas, capture bool) (bool, error) {
	if d.handle == nil {
		return false, fmt.Errorf("Vulkan driver closed")
	}
	if (atlas.Revision == 0 && len(atlas.Pixels) != 0) || (atlas.Revision != 0 && len(atlas.Pixels) != AtlasSize*AtlasSize) {
		return false, fmt.Errorf("invalid coverage atlas")
	}
	if unsafe.Sizeof(Vertex{}) != C.sizeof_VoaVulkanVertex || unsafe.Sizeof(DrawBatch{}) != C.sizeof_VoaVulkanBatch || unsafe.Sizeof(AtlasChange{}) != C.sizeof_VoaVulkanAtlasChange || len(atlas.Changes) > 256 ||
		uint64(len(vertices))+uint64(len(dynamic)) > 67108864/C.sizeof_VoaVulkanVertex || len(batches) > 1000000 {
		return false, fmt.Errorf("invalid Vulkan geometry ABI or length")
	}
	r := C.voa_vk_draw(d.handle, C.uint32_t(width), C.uint32_t(height), C.float(clear[0]), C.float(clear[1]), C.float(clear[2]),
		(*C.VoaVulkanVertex)(unsafe.Pointer(unsafe.SliceData(vertices))), C.uint32_t(len(vertices)), C.uint64_t(revision), (*C.VoaVulkanVertex)(unsafe.Pointer(unsafe.SliceData(dynamic))), C.uint32_t(len(dynamic)),
		(*C.VoaVulkanBatch)(unsafe.Pointer(unsafe.SliceData(batches))), C.uint32_t(len(batches)), (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(atlas.Pixels))), C.uint64_t(atlas.Revision), C.uint64_t(atlas.Base), (*C.VoaVulkanAtlasChange)(unsafe.Pointer(unsafe.SliceData(atlas.Changes))), C.uint32_t(len(atlas.Changes)), flag(capture))
	if r < 0 {
		return false, fmt.Errorf("Vulkan: %s", C.GoString(C.voa_vk_error(d.handle)))
	}
	return r > 0, nil
}

// Stats returns queue counters and the currently allocated target extent.
func (d *Driver) Stats() Stats {
	if d.handle == nil {
		return Stats{}
	}
	s := C.voa_vk_stats(d.handle)
	return Stats{
		Width: uint32(s.width), Height: uint32(s.height), Format: uint32(s.format), ViewFormat: uint32(s.viewFormat),
		DeviceType: uint32(s.deviceType), Generations: uint32(s.generations),
		Submitted: uint64(s.submitted), Presented: uint64(s.presented), AtlasUploads: uint64(s.atlasUploads), AtlasBytes: uint64(s.atlasBytes), GeometryBytes: uint64(s.geometryBytes), DynamicBytes: uint64(s.dynamicBytes), StagingBytes: uint64(s.stagingBytes), ValidationErrors: uint32(s.validationErrors),
		Device: C.GoString(&s.device[0]),
	}
}

// Read copies bytes captured from the GPU target before presentation, only
// when readback was requested and the submit fence has signaled.
func (d *Driver) Read(bytes []byte) (bool, error) {
	if d.handle == nil || len(bytes) == 0 || len(bytes) > 67108864 {
		return false, fmt.Errorf("invalid Vulkan readback")
	}
	r := C.voa_vk_read(d.handle, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(bytes))), C.uint32_t(len(bytes)))
	if r < 0 {
		return false, fmt.Errorf("Vulkan readback unavailable: %s", C.GoString(C.voa_vk_error(d.handle)))
	}
	return r > 0, nil
}

// Compiled reports whether the native Vulkan driver is included in this build.
func Compiled() bool { return true }
