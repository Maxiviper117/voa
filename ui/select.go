package ui

// SelectControl pairs a selection trigger with the overlay containing its choices.
type SelectControl struct {
	*Control
	Popup Overlay
}

// Select is a controlled choice popup; the popup is modal in this MVP.
// Disabled and BeforeAction apply to opening and choosing; Cancel remains
// available so a disabled or vetoed selection cannot trap focus.
func Select(s *Scope, label string, value *Signal[string], items []string, focus func() *FocusScope, opts ControlOptions) *SelectControl {
	sc := &SelectControl{}
	labelNode := Text("", "")
	chevron := Icon("voa/chevron-down", "")
	trigger := Box("", labelNode, chevron)
	sc.Control = &Control{Root: trigger, semantics: Semantics{Role: "select", Name: label}}
	sc.activate = func(float64, float64) {
		f := focus()
		if f == nil || f.OverlayOpen() {
			return
		}
		sc.state.Open = true
		sc.refresh()
		f.ShowAnchored(sc.Root, sc.Popup.Root, sc.Popup.Controls, func() { sc.state.Open = false; sc.refresh() })
	}
	sc.key = func(e ControlInput) bool { return checkKey(sc.Control, e) }
	attach(s, sc.Control, opts, map[string]slot{
		"root":      {trigger, "h-9 px-3 flex-row items-center justify-between gap-2", "bg-white border border-zinc-300 rounded-lg hover:bg-zinc-50 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100"},
		"label":     {labelNode, "text-sm", "text-zinc-950 disabled:text-zinc-400"},
		"indicator": {chevron, "size-4", "text-zinc-500 disabled:text-zinc-400"},
	}, nil)
	var rows []*Node
	for _, item := range items {
		option := item
		b := ActionButton(s, option, func() { value.Set(option); focus().CloseOverlay() }, ControlOptions{Disabled: opts.Disabled, BeforeAction: opts.BeforeAction, Styles: Styles{Instance: Classes{"root": "bg-white text-zinc-950 border-zinc-300 hover:bg-zinc-100 checked:bg-zinc-100 checked:border-zinc-500"}}})
		b.semantics.Role = "option"
		b.group = sc
		b.groupKey = option
		s.Effect(func(r Read) { b.state.Checked = value.Get(r) == option; b.refresh() })
		sc.Popup.Controls = append(sc.Popup.Controls, b)
		rows = append(rows, b.Root)
	}
	cancel := ActionButton(s, "Cancel", func() { focus().CloseOverlay() }, ControlOptions{Styles: Styles{Instance: Classes{"root": "bg-zinc-100 text-zinc-950 border-zinc-100 hover:bg-zinc-200"}}})
	rows = append(rows, cancel.Root)
	sc.Popup.Controls = append(sc.Popup.Controls, cancel)
	sc.Popup.Root = Box("bg-white rounded-lg border border-zinc-300 p-1 gap-1", rows...)
	s.Effect(func(r Read) { v := value.Get(r); labelNode.Label = v; sc.semantics.Value = v })
	return sc
}
