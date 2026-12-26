package scene

import "time"

// PointerType identifies native pointer hardware. Zero is the legacy mouse
// input contract, including synthetic events.
type PointerType uint8

const (
	// PointerMouse identifies a native mouse or trackpad.
	PointerMouse PointerType = iota + 1
	// PointerTouch identifies a touchscreen contact.
	PointerTouch
	// PointerPen identifies a stylus contact.
	PointerPen
)

// ControlInput carries platform input for dispatch to the focused or hit-tested control.
type ControlInput struct {
	Kind                                                        int
	PointerID                                                   uint64
	PointerType                                                 PointerType
	Primary                                                     bool // native primary interaction; ignored for legacy pointer type zero
	X, Y                                                        float64
	ScrollY                                                     float64 // native wheel delta in logical pixels; positive scrolls down
	Key                                                         int
	Shift, Repeat                                               bool
	Ctrl                                                        bool
	AccessibilityID, AccessibilityRevision, AccessibilitySerial uint64
	AccessibilityAction                                         AccessibleAction
	AccessibilityProgress                                       float64
	ClipboardID                                                 uint64
	ClipboardOK                                                 bool
	IMEGeneration, IMESerial                                    uint64
	IMEUpdate                                                   IMEUpdate `json:",omitzero"`
	Drop                                                        *DropEvent
	Text                                                        string
	At                                                          time.Time
}

// ControlFrame carries detached geometry from the exact presented tree.
type ControlFrame struct {
	Input  ControlInput
	Bounds []Rect
}

// ClipboardRequest transfers a single explicit user intent to the OS owner.
// A zero ID means no request. A write must succeed before a cut may edit.
type ClipboardRequest struct {
	ID    uint64
	Write bool
	Text  string
}

// ClipboardResultKind identifies the ordered completion, not typing or a shortcut.
const ClipboardResultKind = 12

// MaxClipboardBytes bounds UTF-8 payloads before native allocation or transport.
const MaxClipboardBytes = 1 << 20
