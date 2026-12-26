package scene

import (
	"strings"
	"testing"
)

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

func TestSelectMetadata(t *testing.T) {
	for _, n := range []AccessibleControl{
		{Role: AccessibleSelectRole, Value: "High", Checked: true},
		{Role: AccessibleOptionRole, Value: "private"},
		{Role: AccessibleSelectRole, Value: strings.Repeat("x", MaxAccessibleTextBytes+1)},
		{Role: AccessibleSelectRole, Value: string([]byte{0xff})},
		{Role: AccessibleButtonRole, Value: "private"},
		{Role: AccessibleSelectRole, Progress: 1},
		{Role: AccessibleOptionRole, Mixed: true},
	} {
		if n.Valid() || n.Accepts(AccessibleClick, 0) {
			t.Fatal("invalid", n)
		}
	}
	for _, n := range []AccessibleControl{{Role: AccessibleSelectRole, Value: "High"}, {Role: AccessibleOptionRole, Checked: true}, {Role: AccessibleOptionRole}} {
		if !n.Valid() || !n.Accepts(AccessibleClick, 0) || n.Accepts(AccessibleSetProgress, 0) {
			t.Fatal("admission", n)
		}
		n.Disabled = true
		if n.Accepts(AccessibleClick, 0) {
			t.Fatal("disabled", n)
		}
	}
}
