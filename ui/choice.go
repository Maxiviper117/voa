package ui

// ChoiceButton sets the shared selection to choice when the button is activated.
func ChoiceButton(s *Scope, label, choice string, selection *Signal[string], opts ControlOptions) *Control {
	c := ActionButton(s, label, func() { selection.Set(choice) }, opts)
	c.semantics.Role = "tab"
	c.group = selection
	c.groupKey = choice
	c.groupSelect = true
	s.Effect(func(r Read) { c.state.Checked = selection.Get(r) == choice; c.refresh() })
	return c
}

// Overlay owns a portal-like native layer and its separate tab sequence. This
// first version is a single modal (no stacked dialog/popover nesting).
