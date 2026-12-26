//go:build !android && (linux || (windows && amd64))

package platform

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestHardwareSelection(t *testing.T) {
	for _, tc := range []struct {
		driver, name string
		want         bool
	}{
		{"direct3d12", "NVIDIA GeForce RTX 3060", true}, {"vulkan", "Intel UHD Graphics", true}, {"vulkan", "AMD Radeon Graphics", true},
		{"vulkan", "llvmpipe (LLVM)", false}, {"vulkan", "Google SwiftShader", false}, {"direct3d12", "Microsoft Basic Render Driver", false}, {"software", "", false}, {"vulkan", "unknown", false},
	} {
		if hardware(tc.driver, tc.name) != tc.want {
			t.Errorf("wrong classification: %+v", tc)
		}
	}
}

func TestUnavailableGPU(t *testing.T) {
	if os.Getenv("VOA_TEST_SELECTION") == "" {
		t.Skip("set VOA_TEST_SELECTION to exercise GPU fallback")
	}
	t.Setenv("SDL_GPU_DRIVER", "voa-unavailable")
	if w, a, err := OpenRenderer("GPU", 400, 300, GPU); err == nil {
		a.Close()
		w.Close()
		t.Fatal("unavailable GPU accepted")
	}
	w, a, err := OpenRenderer("Auto", 400, 300, Auto)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	if !a.OwnCPU() || !a.AdaptiveCPU() {
		t.Fatal("Auto failed to select adaptive CPU")
	}
}

func TestRendererLifecycle(t *testing.T) {
	if os.Getenv("VOA_TEST_SELECTION") == "" {
		t.Skip("requires supported SDL3 hardware")
	}
	for _, mode := range []Renderer{Auto, CPU, GPU} {
		func() {
			w, a, err := OpenRenderer("Voa selection", 400, 300, mode)
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			defer a.Close()
			if w.accelerated != (mode != CPU) || a.OwnCPU() != (mode == CPU) {
				t.Fatal("incorrect renderer", mode)
			}
			tile := scene.Box("size-16 bg-zinc-950", scene.Text("Move", "text-xl"))
			root := scene.Box("bg-white", tile)
			if _, err = a.PrepareMotionScene(root); err != nil {
				t.Fatal(err)
			}
			poses := []LayerPose{{Node: tile, X: 18, Scale: 1, Opacity: 1}}
			draw := func(path string) bool {
				st, err := a.MotionFrame(poses, path)
				if err != nil {
					t.Fatalf("mode %d: %v", mode, err)
				}
				return st.GeometryCalls != 0
			}
			if !draw("") {
				t.Fatal("first frame skipped")
			}
			draw("")
			if draw("") {
				t.Fatal("unchanged frame presented")
			}
			if !w.injectChange(false) {
				t.Fatal("expose injection")
			}
			if !draw("") {
				t.Fatal("expose skipped")
			}
			poses[0].X++
			if !draw("") || !draw(filepath.Join(t.TempDir(), "frame.png")) {
				t.Fatal("changed/readback frame skipped")
			}
			if err = a.RecreateDrawable(420, 320); err != nil {
				t.Fatal(err)
			}
			if !draw("") {
				t.Fatal("resize skipped")
			}
			if st, err := a.Frame(root, true, ""); err != nil || st.GeometryCalls == 0 {
				t.Fatalf("static frame: %+v %v", st, err)
			}
			if st, err := a.Frame(root, false, ""); err != nil || st.GeometryCalls != 0 {
				t.Fatalf("unchanged static frame: %+v %v", st, err)
			}
			if !draw("") {
				t.Fatal("transition to motion skipped")
			}
			original := legacyTestIdentity(w)
			if mode != CPU {
				if !w.injectChange(true) {
					t.Fatal("loss injection")
				}
				if mode == GPU {
					if _, err = a.MotionFrame(poses, ""); err == nil {
						t.Fatal("explicit GPU silently fell back")
					}
					return
				}
				if err = w.queuePointer(2, 55, 33); err != nil {
					t.Fatal(err)
				}
				if !draw("") || !a.blend.tiled() || legacyTestIdentity(w) != original {
					t.Fatal("fallback lost window or scene")
				}
				for i := 0; i < 128; i++ {
					kind, x, y := w.PointerEvent(1)
					if kind == 2 && x == 55 && y == 33 {
						return
					}
				}
				t.Fatal("queued pointer lost")
			}
		}()
	}
}
