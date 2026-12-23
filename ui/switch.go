package ui

// Switch binds an on or off setting to a boolean signal.
func Switch(s *Scope, label string, value *Signal[bool], opts ControlOptions) *Control {
	knob := Box("")
	track := Box("", knob)
	lbl := Text(label, "")
	root := Box("", track, lbl)
	c := &Control{Root: root, semantics: Semantics{Role: "switch", Name: label}}
	c.activate = func(float64, float64) { value.Update(func(v bool) bool { return !v }) }
	c.key = func(e ControlInput) bool { return checkKey(c, e) }
	return attach(s, c, opts, map[string]slot{
		"root":      {root, "h-7 flex-row items-center gap-3", ""},
		"control":   {track, "flex-row w-9 h-5 p-0.5 items-center", "bg-zinc-300 rounded-full justify-start checked:bg-zinc-950 checked:justify-end focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100"},
		"indicator": {knob, "size-4", "bg-white rounded-full"},
		"label":     {lbl, "text-sm", "text-zinc-950 disabled:text-zinc-400"},
	}, func(r Read) { c.state.Checked = value.Get(r) })
}
