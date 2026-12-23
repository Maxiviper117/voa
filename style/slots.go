package style

import (
	"fmt"
	"sort"
	"strings"
)

// Classes styles semantic slots. Unknown slots or variants are rejected.
type Classes map[string]string

// ControlState captures the interaction flags used to select conditional classes.
type ControlState struct{ Checked, Indeterminate, Disabled, Hover, FocusVisible, Open, Highlighted bool }

func (s ControlState) has(v string) (bool, error) {
	switch v {
	case "checked":
		return s.Checked, nil
	case "indeterminate":
		return s.Indeterminate, nil
	case "disabled":
		return s.Disabled, nil
	case "hover":
		return s.Hover, nil
	case "focus-visible":
		return s.FocusVisible, nil
	case "highlighted":
		return s.Highlighted, nil
	case "open":
		return s.Open, nil
	default:
		return false, fmt.Errorf("unsupported variant %q", v)
	}
}

// Styles combines theme, variant and instance classes with the unstyled option.
type Styles struct {
	Theme, Variant, Instance Classes
	Unstyled                 bool
}

// ResolveClasses applies defaults, theme, variant and instance in that order.
// Within a layer, base utilities precede active variants; more specific (combined)
// variants win. ParseClasses resolves property conflicts, including overlapping p/px.
func ResolveClasses(state ControlState, layers ...string) (Style, error) {
	var active []string
	for _, layer := range layers {
		type rule struct {
			utility     string
			specificity int
		}
		var rules []rule
		for _, token := range strings.Fields(layer) {
			pieces := strings.Split(token, ":")
			utility := pieces[len(pieces)-1]
			if _, err := ParseClasses(utility); err != nil {
				return Style{}, err
			}
			ok := true
			for _, v := range pieces[:len(pieces)-1] {
				match, err := state.has(v)
				if err != nil {
					return Style{}, err
				}
				ok = ok && match
			}
			if ok {
				rules = append(rules, rule{utility, len(pieces) - 1})
			}
		}
		sort.SliceStable(rules, func(i, j int) bool { return rules[i].specificity < rules[j].specificity })
		for _, r := range rules {
			active = append(active, r.utility)
		}
	}
	return ParseClasses(strings.Join(active, " "))
}
