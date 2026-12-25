package behavior

import (
	"strings"
	"testing"
)

func TestEditorSelectionAtomic(t *testing.T) {
	s := EditorSelection{Caret: 1, Anchor: 4}
	old := "aé😀z!"
	if got := s.Selected(old); got != "é😀z" {
		t.Fatal(got)
	}
	if got, ok := s.Replace(old, "新\r\nλ\t", 256, true); !ok || got != "a新 λ !" || s.Caret != 5 || s.Anchor != 5 {
		t.Fatal(got, ok, s)
	}
	before := s
	for _, raw := range []string{strings.Repeat("x", 300), "\x00", "\xff", "\x1b"} {
		if got, ok := s.Replace("a新 λ !", raw, 256, true); ok || got != "a新 λ !" || s != before {
			t.Fatal("invalid edit mutated selection", s)
		}
	}
}
