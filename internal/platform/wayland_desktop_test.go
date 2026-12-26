//go:build !android && linux && nativewayland

package platform

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"github.com/Maxiviper117/voa/internal/scene"
)

func TestWaylandNativeCPUDesktop(t *testing.T) {
	if os.Getenv("VOA_WAYLAND_DESKTOP") != "1" {
		t.Skip("requires actual Wayland compositor")
	}
	t.Setenv("VOA_WINDOW_HOST", "wayland")
	if !vulkan.Compiled() {
		if w, a, err := OpenRenderer("Wayland explicit GPU", 320, 240, GPU); err == nil {
			a.Close()
			w.Close()
			t.Fatal("unsupported Wayland GPU silently selected CPU")
		}
	}
	w, a, err := OpenRenderer("Voa Wayland CPU acceptance", 400, 300, CPU)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	if w.HostBackend() != "wayland" || !a.OwnCPU() || legacyTestResources(w, a) {
		t.Fatal("did not open native Wayland CPU")
	}
	if e, err := w.InjectControl(ControlInput{Kind: 4, Text: "ação"}); err != nil || e.Text != "ação" {
		t.Fatalf("native Wayland queue roundtrip: %+v %v", e, err)
	}
	text := scene.Text("Wayland", "text-lg")
	root := scene.Box("bg-white p-4", text)
	draw := func() AtlasStats {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			st, err := a.Frame(root, true, "")
			if err != nil {
				t.Fatal(err)
			}
			if !st.Deferred {
				p := ownraster.New(w.Width, w.Height)
				if err = w.cpuPresent.target.read(p); err != nil || !slices.Equal(p.Pixels, a.own.Canvas().Surface.Pixels) {
					t.Fatalf("committed buffer differs from raster: %v", err)
				}
				return st
			}
			if err = PumpPresentationFixture(w); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("compositor did not release a buffer")
		return AtlasStats{}
	}
	for _, label := range []string{"Wayland", "SDL-free", "Native", "Voa", "Frame 5", "Frame 6", "Frame 7", "Frame 8"} {
		text.Label = label
		draw()
		if err = PumpPresentationFixture(w); err != nil {
			t.Fatal(err)
		}
	}
	m := w.Metrics()
	ResizeFixture(w, m.NativeWidth+40, m.NativeHeight+20)
	draw()
	if now := w.Metrics(); now.NativeWidth != m.NativeWidth+40 || now.NativeHeight != m.NativeHeight+20 {
		t.Fatalf("client resize not reflected: %+v -> %+v", m, now)
	}
	if st, err := a.Frame(root, false, ""); err != nil || st.Deferred || st.PresentationBytes != 0 {
		t.Fatal(st, err)
	}
	h := w.host.(*waylandWindowHost).h
	if st := h.Stats(); st.Commits < 8 || st.Releases < 5 || st.Busy > 3 {
		t.Fatal(st)
	}
	t.Log(h.Stats())
}

func TestWaylandAutomaticDesktop(t *testing.T) {
	if os.Getenv("VOA_WAYLAND_DESKTOP") != "1" {
		t.Skip("requires actual Wayland compositor")
	}
	t.Setenv("VOA_WINDOW_HOST", "")
	t.Setenv("VOA_CPU_PRESENT", "auto")
	for _, policy := range []Renderer{CPU, Auto} {
		func() {
			w, a, e := OpenRenderer("Voa automatic Wayland native host", 320, 240, policy)
			if e != nil {
				t.Fatal(e)
			}
			defer w.Close()
			defer a.Close()
			if w.HostBackend() != "wayland" || legacyTestResources(w, a) {
				t.Fatal("native Wayland not selected", w.HostBackend())
			}
			root := scene.Box("bg-white p-4", scene.Text("Wayland automatic", "text-lg"))
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				st, e := a.Frame(root, true, "")
				if e != nil {
					t.Fatal(e)
				}
				if !st.Deferred {
					return
				}
				if e = PumpPresentationFixture(w); e != nil {
					t.Fatal(e)
				}
				time.Sleep(time.Millisecond)
			}
			t.Fatal("automatic Wayland frame never presented")
		}()
	}
}

func TestWaylandAutomaticUnavailable(t *testing.T) {
	t.Setenv("VOA_WINDOW_HOST", "native")
	t.Setenv("VOA_CPU_PRESENT", "auto")
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "voa-absent")
	t.Setenv("WAYLAND_SOCKET", "")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	for _, mode := range []string{"native", "auto", "wayland"} {
		if mode == "auto" && legacySDL {
			continue
		}
		t.Setenv("VOA_WINDOW_HOST", mode)
		w, a, e := OpenRenderer("Unavailable Wayland", 320, 240, CPU)
		if e == nil {
			a.Close()
			w.Close()
			t.Fatalf("%s silently selected another host", mode)
		}
		if !strings.Contains(strings.ToLower(e.Error()), "wayland") {
			t.Fatal(e)
		}
	}
}
