//go:build !android && !nativeonly && (legacysdl || sdl3gpu) && (linux || (windows && amd64))

package platform

import "unsafe"

func legacyTestResources(w *Window, a *AtlasRenderer) bool {
	return w.w != nil || w.r != nil || w.t != nil || a.tex != nil || (w.state != nil && w.state.watch != nil)
}
func legacyTestRenderer(w *Window) bool    { return w.r != nil }
func legacyTestIdentity(w *Window) uintptr { return uintptr(unsafe.Pointer(w.w)) }
func openCPUContractRenderer(title string, width, height int, target *memoryCPUSurface) (*Window, *AtlasRenderer, error) {
	return openRenderer(title, width, height, CPU, func(unsafe.Pointer) cpuSurface { return target })
}
func legacyTestRenderResources(w *Window, a *AtlasRenderer) bool {
	return w.r != nil || w.t != nil || a.tex != nil
}
