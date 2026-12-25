//go:build nativevulkan && (linux || (windows && amd64))

package vulkan

import "testing"

func TestNativeSurfacePolicy(t *testing.T) {
	for _, s := range []Surface{
		{Kind: SurfaceWayland, Headless: true},
		{Kind: SurfaceKind(99), Headless: true},
		{Headless: true, VerifySoftware: true},
		{Kind: SurfaceWayland, Connection: 1, Window: 1, VerifySoftware: true},
		{Kind: SurfaceWayland, Connection: 1, Window: 1, VerifySoftware: true, Validation: true},
		{Kind: SurfaceWayland},
		{Headless: true, PresentHook: 1},
		{Headless: true, PresentHook: 1, PresentContext: 1},
		{Connection: 1, Window: 1, PresentHook: 1, PresentContext: 1},
	} {
		if d, err := Open(s); err == nil {
			d.Close()
			t.Fatalf("invalid native WSI policy accepted: %+v", s)
		}
	}
}
