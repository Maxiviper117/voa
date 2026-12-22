package ui

// ActionButton binds a labeled button to an activation callback and reactive control options.
func ActionButton(s *Scope, label string, onClick func(), opts ControlOptions) *Control {
	n := Button(label, "", nil)
	c := &Control{Root: n, semantics: Semantics{Role: "button", Name: label}}
	c.activate = func(float64, float64) {
		if onClick != nil {
			onClick()
		}
	}
	c.key = func(e ControlInput) bool { return checkKey(c, e) }
	return attach(s, c, opts, map[string]slot{"root": {n, "h-9 px-4 text-sm", "rounded-lg bg-zinc-950 text-white font-normal border border-zinc-950 hover:bg-zinc-700 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100 disabled:border-zinc-200 disabled:text-zinc-400"}}, nil)
}
