package platform

import "time"

type ControlInput struct {
	Kind          int
	X, Y          float64
	Key           int
	Shift, Repeat bool
	Text          string
	At            time.Time
}
