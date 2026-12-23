package ui

// Disclosure returns a toggle and a content view whose visibility follows opened.
func Disclosure(s *Scope, label string, opened *Signal[bool], content *Node, opts ControlOptions) (*Control, *Node) {
	c := ActionButton(s, label, func() { opened.Update(func(v bool) bool { return !v }) }, opts)
	c.semantics.Role = "disclosure"
	wrapper := Box("gap-2", c.Root)
	s.Effect(func(r Read) {
		v := opened.Get(r)
		c.state.Open = v
		c.refresh()
		c.Root.Label = label
		if v {
			wrapper.Children = []*Node{c.Root, content}
		} else {
			wrapper.Children = []*Node{c.Root}
		}
	})
	return c, wrapper
}

// ChoiceButton reflects an externally controlled selection. Used for segmented tabs.
