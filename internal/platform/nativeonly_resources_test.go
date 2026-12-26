//go:build !android && (nativeonly || (!legacysdl && !sdl3gpu)) && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"runtime"
)

func legacyTestResources(*Window, *AtlasRenderer) bool { return false }
func legacyTestRenderer(*Window) bool                  { return false }
func legacyTestIdentity(*Window) uintptr               { return 0 }
func openCPUContractRenderer(_ string, width, height int, target *memoryCPUSurface) (*Window, *AtlasRenderer, error) {
	runtime.LockOSThread()
	h := newNativeHostFixture(width, height)
	if h == nil {
		runtime.UnlockOSThread()
		return nil, nil, fmt.Errorf("native fixture unavailable")
	}
	return pairNativeHost(h, target, CPU)
}
func legacyTestRenderResources(*Window, *AtlasRenderer) bool { return false }
