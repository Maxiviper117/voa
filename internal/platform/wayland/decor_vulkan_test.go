//go:build linux && nativewayland && nativevulkan

package wayland

import (
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/platform/vulkan"
)

func TestWaylandDecorationVulkanPresentHook(t *testing.T) {
	if os.Getenv("VOA_VULKAN_HEADLESS") != "1" {
		t.Skip("requires explicit headless Vulkan verification")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, e := openFixture(320, 240)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	if !h.fixtureDecorConfigure(1, true, false, false, true, 0, 0) {
		t.Fatal("configure")
	}
	m, _ := h.Metrics()
	if ok, e := h.PrepareGPU(m.Width, m.Height); e != nil || !ok {
		t.Fatal(ok, e)
	}
	if s := h.fixtureDecorStats(); s.Reserved != 4 || s.Busy != 0 || s.Stages != 0 || s.Commits != 0 {
		t.Fatal("geometry committed before acquire", s)
	}
	hook, context := h.GPUPresentHook()
	driver, e := vulkan.Open(vulkan.Surface{Headless: true, Validation: true, Readback: true, PresentHook: hook, PresentContext: context})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if errors := driver.Close(); errors != 0 {
			t.Fatal("validation", errors)
		}
	}()
	if ok, e := driver.Draw(0, uint32(m.Height), [3]float32{0, 0, 0}, nil, nil, vulkan.Atlas{}, false); e != nil || ok {
		t.Fatal("zero extent not deferred", ok, e)
	}
	if s := h.fixtureDecorStats(); s.Busy != 0 || s.Stages != 0 || s.Commits != 0 {
		t.Fatal("deferred acquire handed off buffers", s)
	}
	present := func() {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		m, _ := h.Metrics()
		for time.Now().Before(deadline) {
			ok, e := driver.Draw(uint32(m.Width), uint32(m.Height), [3]float32{0, 0, 0}, nil, nil, vulkan.Atlas{}, true)
			if e != nil {
				t.Fatal(e)
			}
			if ok {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("real Vulkan present timed out")
	}
	present()
	if s := h.fixtureDecorStats(); s.Busy != 4 || s.Stages != 1 || s.Commits != 1 || s.Reserved != 0 {
		t.Fatal("late hook not committed", s)
	}
	// If the GPU never acquires, successive configure requests replace only
	// private reservations: no additional compositor-owned buffers.
	for i := 2; i <= 5; i++ {
		if !h.fixtureDecorConfigure(uint32(i), true, false, false, true, 380+i, 300+i) {
			t.Fatal("configure")
		}
		m, _ = h.Metrics()
		if ok, e := h.PrepareGPU(m.Width, m.Height); e != nil || !ok {
			t.Fatal(ok, e)
		}
		if s := h.fixtureDecorStats(); s.Busy != 4 || s.Stages != 1 || s.Commits != 1 || s.Reserved != 4 {
			t.Fatal("superseded reservation handed off", s)
		}
	}
	present()
	if s := h.fixtureDecorStats(); s.Busy != 8 || s.Stages != 2 || s.Commits != 2 {
		t.Fatal(s)
	}
	// Exercise the same hook's failed-present cleanup on a reserved generation.
	if !h.fixtureDecorConfigure(6, true, false, false, true, 420, 360) {
		t.Fatal("configure")
	}
	m, _ = h.Metrics()
	if ok, e := h.PrepareGPU(m.Width, m.Height); e != nil || !ok {
		t.Fatal(ok, e)
	}
	if !h.fixtureGPUPhase(0) || !h.fixtureGPUPhase(-1) {
		t.Fatal("failed present callback")
	}
	if s := h.fixtureDecorStats(); s.Busy != 0 || s.Reserved != 0 || s.Stages != 3 || s.Commits != 2 {
		t.Fatal("failed stage retained compositor buffers", s)
	}
	if ok, e := h.PrepareGPU(m.Width, m.Height); e != nil || !ok {
		t.Fatal(ok, e)
	}
	present()
	if s := h.fixtureDecorStats(); s.Busy != 4 || s.Stages != 4 || s.Commits != 3 {
		t.Fatal(s)
	}
	t.Logf("genuine headless WSI plus decoration fixture: %+v, GPU %+v", h.fixtureDecorStats(), driver.Stats())
}
