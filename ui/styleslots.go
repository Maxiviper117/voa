package ui

import "github.com/Maxiviper117/voa/style"

// Classes assigns utility classes to named parts of a component.
type Classes = style.Classes

// ControlState provides the interaction flags used by conditional utilities.
type ControlState = style.ControlState

// Styles layers theme, variant and instance overrides for component slots.
type Styles = style.Styles

// ResolveClasses evaluates state-dependent utilities across ordered class layers.
func ResolveClasses(state ControlState, layers ...string) (Style, error) {
	return style.ResolveClasses(state, layers...)
}

type slot struct {
	n                    *Node
	structural, defaults string
}

func styleSlots(state ControlState, slots map[string]slot, options Styles) {
	for _, m := range []Classes{options.Theme, options.Variant, options.Instance} {
		for k := range m {
			if _, ok := slots[k]; !ok {
				panic("unknown style slot " + k)
			}
		}
	}
	for k, v := range slots {
		d := v.defaults
		if options.Unstyled {
			d = ""
		}
		s, e := ResolveClasses(state, v.structural, d, options.Theme[k], options.Variant[k], options.Instance[k])
		if e != nil {
			panic(e)
		}
		v.n.Style = s
	}
}
