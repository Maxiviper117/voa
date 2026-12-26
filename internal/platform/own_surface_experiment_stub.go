//go:build !android && (nativeonly || !legacysdl || sdl3gpu) && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"image"
)

// OwnWindowSurface is the unsupported legacy surface experiment on this build.
type OwnWindowSurface struct{}

// OpenOwnWindowSurface opens an experimental software framebuffer window.
func OpenOwnWindowSurface(w, h int) (*OwnWindowSurface, error) {
	return nil, fmt.Errorf("SDL2 experiment only")
}

// Close releases the native software window.
func (n *OwnWindowSurface) Close() {}

// Present copies dirty pixels to the native surface, refreshing all pixels when its storage changes.
func (n *OwnWindowSurface) Present(s *ownraster.Surface, damage []image.Rectangle) (int, error) {
	return 0, fmt.Errorf("SDL2 experiment only")
}

// Verify reports that the legacy experiment is unavailable.
func (n *OwnWindowSurface) Verify(s *ownraster.Surface) error {
	return fmt.Errorf("SDL2 experiment only")
}

// Render is not implemented by the SDL3 experimental stub.
func (n *OwnWindowSurface) Render(w, h int, paint func(*ownraster.Surface, bool) ([]image.Rectangle, error)) (int, error) {
	return 0, fmt.Errorf("SDL2 experiment only")
}
