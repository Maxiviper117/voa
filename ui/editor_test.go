package ui

import "testing"

func TestEditorCaret(t *testing.T) {
	if n := Editor("aé", "text-sm", true); n.Caret != 2 || n.Label != "aé" {
		t.Fatal(n)
	}
	if Editor("idle", "", false).Caret != -1 {
		t.Fatal("unfocused caret")
	}
}
