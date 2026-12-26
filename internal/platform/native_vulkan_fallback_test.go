//go:build !android && nativevulkan && (linux || (windows && amd64))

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
			if err = w.cpuPresent.target.read(out); err != nil || !slices.Equal(out.Pixels, a.own.Canvas().Surface.Pixels) {
				t.Fatal("fallback pixels differ", err)
			}
		}()
	}
}

func TestNativeVulkanStartupSameHostFallback(t *testing.T) {
	for _, policy := range []Renderer{Auto, GPU} {
		func() {
			runtime.LockOSThread()
			native := newNativeHostFixture(320, 240)
			if native == nil {
				runtime.UnlockOSThread()
				t.Fatal("host fixture unavailable")
			}
			h := &vulkanFallbackHost{native}
			// Invalid explicit surface triggers the same qualification failure
			// branch without touching physical hardware or real desktop sessions.
			w, a, e := pairVulkanHost(h, vulkan.Surface{Kind: vulkan.SurfaceKind(99)}, policy)
			if policy == GPU {
				if e == nil {
					a.Close()
					w.Close()
					t.Fatal("explicit GPU silently fell back")
				}
				if native.handle != nil {
					t.Fatal("failed GPU host leaked")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			defer w.Close()
			defer a.Close()
			if w.host != h || w.vulkan != nil || !a.OwnCPU() || w.state.policy != Auto {
				t.Fatal("CPU did not retain exact native owner")
			}
			root := scene.Box("bg-white p-4", scene.Text("Same owner", "text-lg"))
			st, e := a.Frame(root, true, "")
			if e != nil || st.Deferred || st.PresentationBytes != 320*240*4 {
				t.Fatal(st, e)
			}
			out := ownraster.New(w.Width, w.Height)
			if e = w.cpuPresent.target.read(out); e != nil || !slices.Equal(out.Pixels, a.own.Canvas().Surface.Pixels) {
				t.Fatal("CPU result differs", e)
			}
		}()
	}
}
