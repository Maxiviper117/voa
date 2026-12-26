package scene

import "math"

// AccessibilityClickKind identifies validated semantic activation, not a
// synthesized pointer or keyboard event.
const AccessibilityClickKind = 16

// AccessibleRole restricts native exposure to explicitly supported controls.
type AccessibleRole uint8

// Supported semantic roles.
const (
	// AccessibleSwitchRole identifies a checkable switch.
	AccessibleSwitchRole AccessibleRole = iota
	// AccessibleButtonRole identifies a command button.
	AccessibleButtonRole
	// AccessibleSliderRole identifies an integer 0–100 slider.
	AccessibleSliderRole
	// AccessibleCheckboxRole identifies a checkable or mixed checkbox.
	AccessibleCheckboxRole
	// AccessibleRadioRole identifies a mutually exclusive option.
	AccessibleRadioRole
)

// AccessibleAction identifies the specific semantic intent.
type AccessibleAction uint8

// Supported semantic actions.
const (
	// AccessibleClick activates a switch, button, checkbox or radio option.
	AccessibleClick AccessibleAction = iota
	// AccessibleSetProgress requests an absolute slider value.
	AccessibleSetProgress
	// AccessibleIncrement increases slider progress.
	AccessibleIncrement
	// AccessibleDecrement decreases slider progress.
	AccessibleDecrement
)

// AccessibleControl is a detached actor projection, never an editor value.
type AccessibleControl struct {
	ID                uint64
	Name              string
	Checked, Disabled bool
	Mixed             bool
	Role              AccessibleRole
	Progress          int
}

// AccessibleNode carries the projected control and clipped physical bounds
// of the accepted frame. No live control pointer crosses the actor boundary.
type AccessibleNode struct {
	AccessibleControl
	Bounds Rect
}

// AccessibilityFrame is offered to the native host only after presentation.
type AccessibilityFrame struct {
	Revision uint64
	Nodes    []AccessibleNode
}

// Valid reports whether the role-specific metadata is supported.
func (c AccessibleControl) Valid() bool {
	switch c.Role {
	case AccessibleSwitchRole, AccessibleRadioRole:
		return !c.Mixed && c.Progress == 0
	case AccessibleCheckboxRole:
		return (!c.Mixed || !c.Checked) && c.Progress == 0
	case AccessibleButtonRole:
		return !c.Checked && !c.Mixed && c.Progress == 0
	case AccessibleSliderRole:
		return !c.Checked && !c.Mixed && c.Progress >= 0 && c.Progress <= 100
	default:
		return false
	}
}

// Accepts validates action compatibility and untrusted range parameters.
func (c AccessibleControl) Accepts(action AccessibleAction, progress float64) bool {
	if c.Disabled || !c.Valid() {
		return false
	}
	switch c.Role {
	case AccessibleSwitchRole, AccessibleButtonRole, AccessibleCheckboxRole:
		return action == AccessibleClick && progress == 0
	case AccessibleRadioRole:
		return !c.Checked && action == AccessibleClick && progress == 0
	case AccessibleSliderRole:
		switch action {
		case AccessibleSetProgress:
			return !math.IsNaN(progress) && progress >= 0 && progress <= 100
		case AccessibleIncrement, AccessibleDecrement:
			return progress == 0
		}
	}
	return false
}
