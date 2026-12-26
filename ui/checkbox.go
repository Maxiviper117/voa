package ui

// Checkbox binds a labeled checkbox to a boolean signal.
func Checkbox(s *Scope, label string, value *Signal[bool], opts ControlOptions) *Control {
	activate := func() {
		if opts.Indeterminate != nil && opts.Indeterminate.Peek() {
			s.rt.Batch(func() { opts.Indeterminate.Set(false); value.Set(true) })
			return
		}
		value.Update(func(v bool) bool { return !v })
	}
	return checkbox(s, label, opts, func(r Read) (bool, bool) {
		mixed := false
		if opts.Indeterminate != nil {
			mixed = opts.Indeterminate.Get(r)
		}
		return value.Get(r), mixed
	}, activate)
}

// CheckboxState is one authoritative check state, including a mixed selection.
type CheckboxState uint8

// Checkbox states.
const (
	// CheckboxUnchecked represents no selection.
	CheckboxUnchecked CheckboxState = iota
	// CheckboxChecked represents a complete selection.
	CheckboxChecked
	// CheckboxMixed represents a partial selection.
	CheckboxMixed
)

// TriStateCheckbox binds one typed state to the same checkbox primitive. A
// mixed-state activation emits one checked intent, not two independent writes.
// The supplied state owns indeterminate status; opts.Indeterminate is ignored.
func TriStateCheckbox(s *Scope, label string, value *Signal[CheckboxState], opts ControlOptions) *Control {
	opts.Indeterminate = nil
	return checkbox(s, label, opts, func(r Read) (bool, bool) {
		state := value.Get(r)
		return state == CheckboxChecked, state == CheckboxMixed
	}, func() {
		next := CheckboxChecked
		if value.Peek() == CheckboxChecked {
			next = CheckboxUnchecked
		}
		value.Set(next)
	})
}

func checkbox(s *Scope, label string, opts ControlOptions, read func(Read) (bool, bool), activate func()) *Control {
	mark := Icon("heroicons/check", "")
	dash := Box("")
	shell := Box("")
	lbl := Text(label, "")
	root := Box("", shell, lbl)
	c := &Control{Root: root, semantics: Semantics{Role: "checkbox", Name: label}}
	c.activate = func(float64, float64) { activate() }
	c.key = func(e ControlInput) bool { return checkKey(c, e) }
	return attach(s, c, opts, map[string]slot{
		"root":      {root, "flex-row items-center gap-2.5 h-7", ""},
		"control":   {shell, "size-4.5 items-center justify-center", "rounded border border-zinc-500 bg-white checked:bg-zinc-950 checked:border-zinc-950 indeterminate:bg-zinc-950 indeterminate:border-zinc-950 hover:border-zinc-600 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100 disabled:border-zinc-200"},
		"indicator": {mark, "size-3.5", "text-white disabled:text-zinc-400"},
		"mixed":     {dash, "w-2.5 h-0.5", "bg-white rounded-full disabled:bg-zinc-400"},
		"label":     {lbl, "text-sm", "text-zinc-950 disabled:text-zinc-400"},
	}, func(r Read) {
		c.state.Checked, c.state.Indeterminate = read(r)
		if c.state.Indeterminate {
			shell.Children = []*Node{dash}
		} else if c.state.Checked {
			shell.Children = []*Node{mark}
		} else {
			shell.Children = nil
		}
	})
}
