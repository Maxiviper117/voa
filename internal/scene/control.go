package scene

import "time"

// ControlInput carries platform input for dispatch to the focused or hit-tested control.
type ControlInput struct {
	Kind          int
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
