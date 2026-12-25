//go:build nativevulkan && (linux || (windows && amd64))

package platform

import (
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"github.com/Maxiviper117/voa/internal/scene"
)

// A neutral provider checks same-host recovery without inventing a real
// compositor. GPU rendering here is genuine headless Vulkan.
type vulkanFallbackHost struct{ *nativeWindowHost }

func (h *vulkanFallbackHost) cpuSurface() cpuSurface {
	return &fixtureCPUSurface{host: h.nativeWindowHost}
}

func TestHeadlessVulkanPortableCPUFallback(t *testing.T) {
	if os.Getenv("VOA_VULKAN_HEADLESS") != "1" {
		t.Skip("requires explicit Vulkan validation fixture")
	}
	for _, policy := range []Renderer{Auto, GPU} {
		func() {
			runtime.LockOSThread()
			native := newNativeHostFixture(400, 300)
			if native == nil {
				runtime.UnlockOSThread()
				t.Fatal("host fixture unavailable")
			}
			host := &vulkanFallbackHost{native}
			w, a, err := pairVulkanHost(host, vulkan.Surface{Headless: true, Validation: true, Readback: true}, policy)
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			defer a.Close()
			root := scene.Box("bg-white p-4", scene.Text("GPU to CPU", "text-lg"))
			deadline := time.Now().Add(3 * time.Second)
			for {
				st, e := a.Frame(root, true, "")
				if e != nil {
					t.Fatal(e)
				}
				if !st.Deferred {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("Vulkan presentation timed out")
				}
				time.Sleep(time.Millisecond)
			}
			if w.VulkanFixtureStats().ValidationErrors != 0 {
				t.Fatal(w.VulkanFixtureStats())
			}
			err = a.rebuildVulkan(true, w.Metrics())
			if policy == GPU {
				if err == nil || w.vulkan == nil || w.host != host {
					t.Fatal("explicit GPU silently recovered to CPU", err)
				}
				return
			}
			if err != nil || w.host != host || w.vulkan != nil || !a.OwnCPU() {
				t.Fatalf("portable CPU recovery failed: %v", err)
			}
			st, err := a.Frame(root, true, "")
			if err != nil || st.Deferred || st.PresentationBytes != 400*300*4 {
				t.Fatal(st, err)
			}
			out := ownraster.New(w.Width, w.Height)
			if err = w.cpuPresent.target.read(out); err != nil || !slices.Equal(out.Pixels, a.own.canvas.Surface.Pixels) {
				t.Fatal("fallback pixels differ", err)
			}
		}()
	}
}
