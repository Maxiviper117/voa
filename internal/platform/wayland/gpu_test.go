//go:build linux && nativewayland

package wayland

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type gpuGeometryReport struct {
	Preconfigure, Configured, ResizeDeferred, Fractional, Suspended, Restored, NoFakeHandles bool
	GeometryStages                                                                           uint64
	Width, Height, Scale120                                                                  int
}

func TestWaylandGPUGeometryContract(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := openFixture(100, 70)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	r := gpuGeometryReport{}
	prepare := func(w, height int, want bool) {
		t.Helper()
		ok, e := h.PrepareGPU(w, height)
		if e != nil || ok != want {
			t.Fatalf("prepare %v %v want %v", ok, e, want)
		}
	}
	prepare(100, 70, false)
	r.Preconfigure = true
	if !h.configure(1, 100, 70, false) {
		t.Fatal("configure")
	}
	prepare(100, 70, true)
	prepare(100, 70, true)
	if h.Stats().GPUStages != 1 {
		t.Fatal("unchanged GPU geometry was restaged")
	}
	r.Configured = true
	if !h.configure(2, 120, 90, false) {
		t.Fatal("resize")
	}
	prepare(100, 70, false)
	r.ResizeDeferred = true
	if !h.scale(150) {
		t.Fatal("fractional")
	}
	m, ok := h.Metrics()
	if !ok || m.Width != 150 || m.Height != 113 || m.Scale120 != 150 {
		t.Fatal(m)
	}
	prepare(150, 113, true)
	r.Fractional = true
	r.Width = m.Width
	r.Height = m.Height
	r.Scale120 = m.Scale120
	if !h.configure(3, 0, 0, true) {
		t.Fatal("suspend")
	}
	prepare(150, 113, false)
	r.Suspended = true
	if !h.configure(4, 0, 0, false) {
		t.Fatal("restore")
	}
	prepare(150, 113, true)
	r.Restored = true
	if d, s, ok := h.GPUHandles(); ok || d != 0 || s != 0 {
		t.Fatal("fixture exposed fake native handles")
	}
	r.NoFakeHandles = true
	r.GeometryStages = h.Stats().GPUStages
	if r.GeometryStages != 3 {
		t.Fatal(r)
	}
	if dir := os.Getenv("VOA_WAYLAND_GPU_REPORT"); dir != "" {
		b, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "gpu.json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%+v", r)
}
