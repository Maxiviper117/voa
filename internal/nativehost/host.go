package nativehost

import (
	"github.com/Maxiviper117/voa/internal/platform/display"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/internal/scene"
)

// Wake is a coalesced advisory notification safe for an actor/worker to
// invoke. Its host serializes producer calls against native teardown.
type Wake interface{ Notify() }

// Window owns a native event pump and presented input configuration. Except
// Wake.Notify all methods are called on the native/render owner. Polling
// returns logical event coordinates when UseLogicalInput has been called.
type Window interface {
	Close()
	UseLogicalInput()
	Metrics() display.Metrics
	PollDisplayMetrics()
	RefreshRate() int
	Suspended() bool
	NeedsRedraw() bool
	WakeNotifier() Wake
	SetLiveFrame(func()) func()
	PumpLifecycle() (bool, error)
	PollControl(int) scene.ControlInput
	PollLatestControl(int) scene.ControlInput
	EventError() error
	ResumeIMEInput()
	SetIMEFocus(scene.IMEFocus) bool
	SetDropZones([]scene.DropZone) error
	CompleteDrop(uint64, bool)
	RequestClipboard(scene.ClipboardRequest)
}

// Painter is the production prepared-scene presentation contract. A
// Deferred result never advances the presented hit or input-method geometry.
type Painter interface {
	Close()
	SyncDrawable() error
	RecreateDrawable(int, int) error
	PrepareMotionScene(*scene.Node) (AtlasStats, error)
	MotionFrame([]rendergeo.LayerPose, string) (AtlasStats, error)
	IMECaret(*scene.Node) scene.Rect
}

// AccessibilityWindow optionally receives the semantics of an accepted
// presentation. Platforms that do not support it remain unaffected.
type AccessibilityWindow interface {
	SetAccessibility(scene.AccessibilityFrame)
	CompleteAccessibility(serial, revision uint64)
}

// PresentationRetirer invalidates native input and redraw admission after a
// recoverable failed preparation. Implementations must not acknowledge a
// replacement frame until a genuine current-epoch post.
type PresentationRetirer interface{ RetirePresentation() }
