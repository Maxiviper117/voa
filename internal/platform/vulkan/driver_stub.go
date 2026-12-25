//go:build !nativevulkan || (!linux && (!windows || !amd64))

package vulkan

import "fmt"

// Driver is unavailable without the nativevulkan build tag on supported platforms.
type Driver struct{}

// Open reports that the optional Vulkan backend was not compiled.
func Open(Surface) (*Driver, error) {
	return nil, fmt.Errorf("native Vulkan requires the nativevulkan build tag")
}

// Close releases resources (none without the backend).
func (*Driver) Close() uint32 { return 0 }

// Draw reports that native Vulkan rendering is unavailable.
func (*Driver) Draw(uint32, uint32, [3]float32, []Vertex, []Batch, Atlas, bool) (bool, error) {
	return false, fmt.Errorf("native Vulkan unavailable")
}

// Stats returns empty counters when the backend is unavailable.
func (*Driver) Stats() Stats { return Stats{} }

// Read reports that native Vulkan readback is unavailable.
func (*Driver) Read([]byte) (bool, error) { return false, fmt.Errorf("native Vulkan unavailable") }

// Compiled reports whether the native Vulkan driver is included in this build.
func Compiled() bool { return false }

// DrawScene reports that native Vulkan rendering is unavailable.
func (*Driver) DrawScene(uint32, uint32, [3]float32, []Vertex, uint64, []Vertex, []DrawBatch, Atlas, bool) (bool, error) {
	return false, fmt.Errorf("native Vulkan unavailable")
}
