package platform

import "time"

// ControlInput carries platform input for dispatch to the focused or hit-tested control.
type ControlInput struct {
	Kind          int
	X, Y          float64
	Key           int
	Shift, Repeat bool
	Text          string
	At            time.Time
}
