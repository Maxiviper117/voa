//go:build !android && (linux || (windows && amd64))

package platform

import "github.com/Maxiviper117/voa/internal/nativehost"

// WakeNotifier provides the portable notification contract without changing
// the existing desktop FrameWake API.
func (w *Window) WakeNotifier() nativehost.Wake { return w.NewFrameWake() }

// PumpLifecycle services close/resize/lifecycle without consuming ordered
// application input, as required by the shared receipt barrier.
func (w *Window) PumpLifecycle() (bool, error) { return PumpLifecycle(w) }

var _ nativehost.Window = (*Window)(nil)
var _ nativehost.Painter = (*AtlasRenderer)(nil)
