package scene

import "testing"

func TestChoiceMetadata(t *testing.T) {
	for role := AccessibleSwitchRole; role <= AccessibleRadioRole; role++ {
		for _, mixed := range []bool{false, true} {
			for _, checked := range []bool{false, true} {
				n := AccessibleControl{Role: role, Mixed: mixed, Checked: checked}
				want := (!mixed || role == AccessibleCheckboxRole && !checked) && (!checked || (role != AccessibleButtonRole && role != AccessibleSliderRole))
				if n.Valid() != want {
					t.Fatal("role flags", n, want)
				}
				click := want && role != AccessibleSliderRole && !(role == AccessibleRadioRole && checked)
				if n.Accepts(AccessibleClick, 0) != click {
					t.Fatal("click", n, click)
				}
				n.Disabled = true
				if n.Accepts(AccessibleClick, 0) {
					t.Fatal("disabled click", n)
				}
			}
		}
	}
	for _, n := range []AccessibleControl{{Role: AccessibleCheckboxRole, Progress: 1}, {Role: AccessibleRadioRole, Progress: 1}, {Role: AccessibleRole(255)}} {
		if n.Valid() || n.Accepts(AccessibleClick, 0) {
			t.Fatal("malformed", n)
		}
	}
}
