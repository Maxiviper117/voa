//go:build !android && (linux || (windows && amd64))

package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type hostPreferenceReport struct {
	Session, Display, InheritedSocket, ExplicitX11, NoWaylandBuild, LegacySDL, EmptyHints, NativeX11Fallback, LegacyAutoFallback, NoGPUToCPU, StrictNative, PriorityNative bool
}

func TestWaylandPreferenceContract(t *testing.T) {
	var r hostPreferenceReport
	require := func(ok bool, label string) {
		t.Helper()
		if !ok {
			t.Fatal(label)
		}
	}
	r.Session = preferWayland("native", "", true, "", "", "WayLand")
	r.Display = preferWayland("native", "", true, "wayland-1", "", "x11")
	r.InheritedSocket = preferWayland("auto", "auto", true, "", "7", "")
	r.ExplicitX11 = !preferWayland("x11", "", true, "wayland-0", "", "wayland")
	r.NoWaylandBuild = !preferWayland("native", "", false, "wayland-0", "", "wayland")
	r.LegacySDL = !preferWayland("sdl", "", true, "wayland-0", "", "wayland") && !preferWayland("auto", "sdl", true, "wayland-0", "", "wayland")
	r.EmptyHints = !preferWayland("native", "", true, "", "", "x11")
	r.NativeX11Fallback = waylandFallback("native", false, CPU, ":0") && waylandFallback("auto", false, GPU, ":0")
	r.LegacyAutoFallback = waylandFallback("auto", true, Auto, "")
	r.NoGPUToCPU = !waylandFallback("auto", true, GPU, "")
	r.StrictNative = !waylandFallback("native", true, CPU, "") && !waylandFallback("wayland", true, CPU, ":0")
	r.PriorityNative = preferWayland("auto", "native", true, "wayland-0", "", "wayland")
	require(r.Session, "session hint")
	require(r.Display, "display hint")
	require(r.InheritedSocket, "one-shot socket")
	require(r.ExplicitX11, "explicit X11")
	require(r.NoWaylandBuild, "build availability")
	require(r.LegacySDL, "legacy constraints")
	require(r.EmptyHints, "no Wayland hint")
	require(r.NativeX11Fallback, "native X11 fallback")
	require(r.LegacyAutoFallback, "legacy Auto fallback")
	require(r.NoGPUToCPU, "explicit GPU")
	require(r.StrictNative, "strict native")
	require(r.PriorityNative, "native CPU transport")
	if out := os.Getenv("VOA_HOST_PREFERENCE_REPORT"); out != "" {
		b, e := json.MarshalIndent(r, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(out, "preference.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", r)
}
