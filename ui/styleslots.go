package ui

import "github.com/Maxiviper117/voa/style"

type Classes = style.Classes
type ControlState = style.ControlState
type Styles = style.Styles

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
