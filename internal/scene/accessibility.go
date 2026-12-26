package scene

// AccessibilityClickKind identifies validated semantic activation, not a
// synthesized pointer or keyboard event.
const AccessibilityClickKind = 16

// AccessibleSwitch is the actor-owned projection; editor values are never
// included in this deliberately bounded initial accessibility contract.
type AccessibleSwitch struct {
	ID                uint64
	Name              string
	Checked, Disabled bool
}

// AccessibleNode carries the projected switch and clipped physical bounds
// of the accepted frame. No live control pointer crosses the actor boundary.
type AccessibleNode struct {
	AccessibleSwitch
	Bounds Rect
}

// AccessibilityFrame is offered to the native host only after presentation.
type AccessibilityFrame struct {
	Revision uint64
	Nodes    []AccessibleNode
}
