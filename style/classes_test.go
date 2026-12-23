package style

import "testing"

func TestResolveClassesLayersAndVariants(t *testing.T) {
	got, err := ResolveClasses(ControlState{Checked: true, FocusVisible: true}, "p-2 bg-slate-900 checked:px-4", "px-3 focus-visible:ring-2 checked:focus-visible:px-5")
	if err != nil {
		t.Fatal(err)
	}
	if got.PX != 20 || got.PY != 8 || got.RingWidth != 2 || got.BG != 0x0f172a {
		t.Fatalf("unexpected resolved style: %+v", got)
	}
}

func TestResolveClassesRejectsInvalidInactiveVariant(t *testing.T) {
	if _, err := ResolveClasses(ControlState{}, "checked:not-a-utility"); err == nil {
		t.Fatal("expected invalid utility to be rejected")
	}
	if _, err := ResolveClasses(ControlState{}, "unknown:bg-white"); err == nil {
		t.Fatal("expected invalid variant to be rejected")
	}
}
