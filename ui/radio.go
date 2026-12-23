package ui

// Radio binds one option in a group to a shared selection signal.
func Radio(s *Scope, label string, value *Signal[string], choice string, opts ControlOptions) *Control {
	dot := Box("")
	shell := Box("")
	lbl := Text(label, "")
	root := Box("", shell, lbl)
	c := &Control{Root: root, semantics: Semantics{Role: "radio", Name: label}, group: value, groupKey: choice, groupSelect: true}
	c.activate = func(float64, float64) { value.Set(choice) }
	c.key = func(e ControlInput) bool { return checkKey(c, e) }
	return attach(s, c, opts, map[string]slot{
		"root":      {root, "flex-row items-center gap-2.5 h-7", ""},
		"control":   {shell, "size-4.5 items-center justify-center", "rounded-full border border-zinc-500 bg-white checked:border-zinc-950 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100"},
		"indicator": {dot, "size-2.5", "rounded-full bg-zinc-950"},
		"label":     {lbl, "text-sm", "text-zinc-950 disabled:text-zinc-400"},
	}, func(r Read) {
		c.state.Checked = value.Get(r) == choice
		if c.state.Checked {
			shell.Children = []*Node{dot}
		} else {
			shell.Children = nil
		}
	})
}
