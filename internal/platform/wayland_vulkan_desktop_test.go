//go:build !android && linux && nativewayland && nativevulkan

package platform

import (
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"github.com/Maxiviper117/voa/internal/platform/wayland"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/internal/threadid"
)

func TestWaylandVulkanDesktop(t *testing.T) {
	if os.Getenv("VOA_WAYLAND_GPU_DESKTOP") != "1" {
		t.Skip("requires actual Wayland compositor and qualified Vulkan driver")
	}
	runtime.LockOSThread()
	h, err := wayland.Open("Voa Wayland Vulkan acceptance", 400, 300)
	if err != nil {
		runtime.UnlockOSThread()
		t.Fatal(err)
	}
	d, s, ok := h.GPUHandles()
	if !ok {
		h.Close()
		runtime.UnlockOSThread()
		t.Fatal("no native Wayland surface")
	}
	host := &waylandWindowHost{h: h, owner: uint64(threadid.Current())}
	w, a, err := pairVulkanHost(host, vulkan.Surface{Kind: vulkan.SurfaceWayland, Connection: d, Window: s, Validation: true, Readback: true, VerifySoftware: os.Getenv("VOA_WAYLAND_GPU_VERIFY_SOFTWARE") == "1"}, GPU)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		a.Close()
		if w.vulkan != nil {
			if n := w.vulkan.Close(); n != 0 {
				t.Errorf("Vulkan validation at teardown: %d", n)
			}
			w.vulkan = nil
		}
		w.Close()
	}()
	if w.HostBackend() != "wayland" || !w.accelerated || a.OwnCPU() || legacyTestResources(w, a) {
		t.Fatal("not native Wayland GPU")
	}
	x := scene.Text("Native Vulkan", "text-lg")
	root := scene.Box("bg-white p-4", x)
	draw := func() {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			st, err := a.Frame(root, true, "")
			if err != nil {
				t.Fatal(err)
			}
			if !st.Deferred {
				return
			}
			if err = PumpPresentationFixture(w); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("Wayland Vulkan presentation timed out")
	}
	for _, label := range []string{"Native Vulkan", "Wayland", "GPU", "No SDL", "Voa"} {
		x.Label = label
		draw()
		if err = PumpPresentationFixture(w); err != nil {
			t.Fatal(err)
		}
	}
	m := w.Metrics()
	ResizeFixture(w, m.NativeWidth+40, m.NativeHeight+20)
	draw()
	if s := w.VulkanFixtureStats(); s.Presented < 6 || s.ValidationErrors != 0 || s.Width != uint32(w.Width) || s.Height != uint32(w.Height) {
		t.Fatal(s)
	}
	t.Log(w.VulkanFixtureStats())
}
