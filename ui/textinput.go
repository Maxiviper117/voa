package ui

// TextInput binds a single-line editor to a string signal.
func TextInput(s *Scope, label string, value *Signal[string], opts ControlOptions) *Control {
	n := makeNode("input", "", "")
	c := &Control{Root: n, semantics: Semantics{Role: "textbox", Name: label}}
	caret := 0
	focused := false
	c.focus = func(v bool) {
		focused = v
		if focused {
			caret = len([]rune(value.Peek()))
			n.Caret = caret
		} else {
			n.Caret = -1
		}
	}
	c.activate = func(float64, float64) {}
	write := func(v string) {
		caret = min(caret, len([]rune(v)))
		value.Set(v)
		if focused {
			n.Caret = caret
		}
	}
	c.text = func(v string) bool {
		old := []rune(value.Peek())
		i := min(caret, len(old))
		add := []rune(v)
		if len(old)+len(add) > 256 {
			return false
		}
		a := append([]rune{}, old[:i]...)
		a = append(a, add...)
		a = append(a, old[i:]...)
		caret = i + len(add)
		write(string(a))
		return true
	}
	c.key = func(e ControlInput) bool {
		old := []rune(value.Peek())
		i := min(caret, len(old))
		switch e.Key {
		case 8:
			if i > 0 {
				caret = i - 1
				write(string(append(append([]rune{}, old[:i-1]...), old[i:]...)))
			}
		case 127:
			if i < len(old) {
				write(string(append(append([]rune{}, old[:i]...), old[i+1:]...)))
			}
		case 1073741904:
			caret = max(0, i-1)
			n.Caret = caret
		case 1073741903:
			caret = min(len(old), i+1)
			n.Caret = caret
		case 1073741898:
			caret = 0
			n.Caret = caret
		case 1073741901:
			caret = len(old)
			n.Caret = caret
		default:
			return false
		}
		return true
	}
	return attach(s, c, opts, map[string]slot{"root": {n, "h-9 px-3 text-sm", "bg-white border border-zinc-300 rounded-lg text-zinc-950 hover:border-zinc-400 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100 disabled:text-zinc-400"}}, func(r Read) {
		v := value.Get(r)
		n.Label = v
		c.semantics.Value = v
		caret = min(caret, len([]rune(v)))
		if focused {
			n.Caret = caret
		}
	})
}
