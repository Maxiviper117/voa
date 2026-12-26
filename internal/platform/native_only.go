//go:build !android && (nativeonly || (!legacysdl && !sdl3gpu)) && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"image"
	"time"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
)

// A native-only binary has no legacy resources, no SDL symbols, and no legacy
// fallback. These guards terminate accidental legacy-only calls explicitly.
const legacySDL = false

type legacyWindow struct{}
type legacyAtlas struct{}
type legacyPresentation struct{}

func unavailableLegacy() error { return fmt.Errorf("legacy SDL backend is not compiled") }
func legacyGPUAvailable() bool { return false }
func openLegacyRenderer(string, int, int, Renderer) (*Window, *AtlasRenderer, error) {
	return nil, nil, unavailableLegacy()
}

// OpenBackend maps the old convenience constructor to the native owner.
func OpenBackend(title string, width, height int, accelerated bool) (*Window, error) {
	policy := CPU
	if accelerated {
		policy = Auto
	}
	w, a, e := OpenRenderer(title, width, height, policy)
	if e != nil {
		return nil, e
	}
	a.Close()
	return w, nil
}
func (w *Window) stopLegacyText()                                        {}
func (w *Window) closeLegacyWindow()                                     {}
func (w *Window) legacyRefreshRate() int                                 { return 0 }
func (w *Window) setLegacyCursor(Cursor) error                           { return unavailableLegacy() }
func (w *Window) queryLegacyMetrics() (DisplayMetrics, bool)             { return DisplayMetrics{}, false }
func (w *Window) resizeLegacyWindow(int, int)                            {}
func (w *Window) queueLegacyResize(int, int)                             {}
func (w *Window) legacyClipboard(scene.ClipboardRequest, *ControlInput)  {}
func legacyWakeKind() uint32                                             { return 0 }
func postLegacyWake(uint32) bool                                         { return false }
func (w *Window) pumpLegacyLifecycle() (bool, error)                     { return false, unavailableLegacy() }
func (w *Window) queueLegacyClose() bool                                 { return false }
func queueLegacyQuit() bool                                              { return false }
func (w *Window) queueLegacyKey(int) bool                                { return false }
func (w *Window) queueLegacyFixtureText() bool                           { return false }
func (w *Window) queueLegacyClick(float64, float64) bool                 { return false }
func (w *Window) queueLegacyText(string) bool                            { return false }
func (w *Window) timedLegacyPointer(int) (int, float64, float64, uint32) { return 1, 0, 0, 0 }
func (w *Window) queueLegacyPointer(int, float64, float64) error         { return unavailableLegacy() }
func (a *AtlasRenderer) recreateLegacyDrawable(int, int) error           { return unavailableLegacy() }
func (w *Window) pollLegacyInput(int) NativeInput                        { return NativeInput{Kind: 1} }
func (w *Window) injectLegacyInput(NativeInput) (NativeInput, error) {
	return NativeInput{}, unavailableLegacy()
}
func (w *Window) pollLegacyControl(int, int) ControlInput { return ControlInput{Kind: 1} }
func (w *Window) injectLegacyControl(ControlInput) (ControlInput, error) {
	return ControlInput{}, unavailableLegacy()
}
func (w *Window) injectLegacyChange(bool) bool       { return false }
func (w *Window) stopLegacyWatch()                   {}
func (w *Window) legacyClosing() bool                { return true }
func (w *Window) legacyChanges(int) int              { return 0 }
func (w *Window) setLegacyLive(uintptr)              {}
func (w *Window) armLegacyLive(bool)                 {}
func (w *Window) rebuildLegacyTarget(bool) error     { return unavailableLegacy() }
func (w *Window) createLegacyTexture(int, int) error { return unavailableLegacy() }
func (w *Window) resizeLegacyTexture(int, int) error { return unavailableLegacy() }
func (a *AtlasRenderer) initLegacyAtlas() error      { return unavailableLegacy() }
func (a *AtlasRenderer) closeLegacyAtlas()           {}
func (a *AtlasRenderer) uploadLegacyAtlas(atlasEntry, unsafe.Pointer) error {
	return unavailableLegacy()
}
func (a *AtlasRenderer) beginLegacyGeometry() error { return unavailableLegacy() }
func (a *AtlasRenderer) drawLegacyGeometry(bool, []rendergeo.Vertex, []rendergeo.Index) error {
	return unavailableLegacy()
}
func (a *AtlasRenderer) presentLegacy(string, *AtlasStats) error { return unavailableLegacy() }
func (o *ownCPU) finishLegacy(*Window, *AtlasStats, []image.Rectangle, time.Time) error {
	return unavailableLegacy()
}
func (w *Window) ownPresentLegacy(*ownraster.Surface) error { return unavailableLegacy() }
func (w *Window) presentLegacyTree(*Node, string) error     { return unavailableLegacy() }
func (w *Window) frameLegacyTree(*Node, bool, []*Node, string) (FrameStats, error) {
	return FrameStats{}, unavailableLegacy()
}
func (w *Window) legacyTreeEvent(*Node, int) (int, bool)  { return 1, false }
func (w *Window) legacyBoardEvent(Board, int) (int, bool) { return 1, false }
func (w *Window) legacyBackend() (string, string)         { return "unavailable", "legacy SDL omitted" }
