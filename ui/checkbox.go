package ui

// Checkbox binds a labeled checkbox to a boolean signal.
func Checkbox(s *Scope, label string, value *Signal[bool], opts ControlOptions) *Control {
	mark := Icon("heroicons/check", "")
	dash := Box("")
	shell := Box("")
	lbl := Text(label, "")
	root := Box("", shell, lbl)
	c := &Control{Root: root, semantics: Semantics{Role: "checkbox", Name: label}}
	c.activate = func(float64, float64) {
		if opts.Indeterminate != nil && opts.Indeterminate.Peek() {
			s.rt.Batch(func() { opts.Indeterminate.Set(false); value.Set(true) })
			return
		}
		value.Update(func(v bool) bool { return !v })
	}
	c.key = func(e ControlInput) bool { return checkKey(c, e) }
	return attach(s, c, opts, map[string]slot{
		"root":      {root, "flex-row items-center gap-2.5 h-7", ""},
		"control":   {shell, "size-4.5 items-center justify-center", "rounded border border-zinc-500 bg-white checked:bg-zinc-950 checked:border-zinc-950 indeterminate:bg-zinc-950 indeterminate:border-zinc-950 hover:border-zinc-600 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100 disabled:border-zinc-200"},
		"indicator": {mark, "size-3.5", "text-white disabled:text-zinc-400"},
		"mixed":     {dash, "w-2.5 h-0.5", "bg-white rounded-full disabled:bg-zinc-400"},
		"label":     {lbl, "text-sm", "text-zinc-950 disabled:text-zinc-400"},
	}, func(r Read) {
		c.state.Checked = value.Get(r)
		if opts.Indeterminate != nil {
			c.state.Indeterminate = opts.Indeterminate.Get(r)
		}
		if c.state.Indeterminate {
			shell.Children = []*Node{dash}
		} else if c.state.Checked {
			shell.Children = []*Node{mark}
		} else {
			shell.Children = nil
		}
	})
}
