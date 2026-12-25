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
	Kind          int
	PointerID     uint64
	PointerType   PointerType
	Primary       bool // native primary interaction; ignored for legacy pointer type zero
	X, Y          float64
	ScrollY       float64 // native wheel delta in logical pixels; positive scrolls down
	Key           int
	Shift, Repeat bool
	Text          string
	At            time.Time
}

// ControlFrame carries detached geometry from the exact presented tree.
type ControlFrame struct {
	Input  ControlInput
	Bounds []Rect
}
