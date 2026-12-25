package behavior

import "testing"

func TestAtomicIMEEdit(t *testing.T) {
	s := EditorSelection{Caret: 3, Anchor: 2, Revision: 5}
	// a é 中 z — selection is 中, delete é (2 bytes) before and z
	// (1 byte) after, then atomically replace selection with Japanese text.
	next, ok := s.ApplyIME("aé中z", "日本", 2, 1, 256)
	if !ok || next != "a日本" || s.Caret != 3 || s.Anchor != 3 || s.Revision != 6 {
		t.Fatal(next, ok, s)
	}
	before := s
	if next, ok = s.ApplyIME("a日本", "x", 1, 0, 256); ok || next != "a日本" || s != before {
		t.Fatal("partial UTF-8 deletion mutated editor", next, s)
	}
	s = EditorSelection{Caret: 2, Anchor: 3, Revision: 6}
	next, ok = s.ApplyIME("aé中z", "", 2, 1, 256)
	if !ok || next != "a中" || s.Caret != 1 || s.Anchor != 2 || s.Revision != 7 {
		t.Fatal("delete without commit lost selection", next, s)
	}
	before = s
	if _, ok = s.ApplyIME(next, "\n", 0, 0, 256); ok || s != before {
		t.Fatal("control character accepted")
	}
	if _, ok = s.ApplyIME(next, "long", 0, 0, 2); ok || s != before {
		t.Fatal("over-limit transaction mutated editor")
	}
}

func TestPortableIMECommitCaret(t *testing.T) {
	s := EditorSelection{Caret: 1, Anchor: 1}
	c := IMECommitCaret{Delta: 0}
	v, ok := s.ApplyIMEWithOptions("az", "😀", 0, 0, 256, IMEOptions{Caret: &c})
	if !ok || v != "a😀z" || s.Caret != 1 || s.Anchor != 1 || s.Revision != 1 {
		t.Fatal(v, s, ok)
	}
	s = EditorSelection{Caret: 1, Anchor: 1}
	c = IMECommitCaret{FromEnd: true, Delta: 1}
	v, ok = s.ApplyIMEWithOptions("az", "😀", 0, 0, 256, IMEOptions{Caret: &c})
	if !ok || v != "a😀z" || s.Caret != 3 || s.Anchor != 3 || s.Revision != 1 {
		t.Fatal(v, s, ok)
	}
	s = EditorSelection{Caret: 1, Anchor: 1}
	before := s
	c = IMECommitCaret{Delta: 1}
	if v, ok = s.ApplyIMEWithOptions("az", "😀", 0, 0, 256, IMEOptions{Caret: &c}); ok || v != "az" || s != before {
		t.Fatal("non-atomic surrogate edit", v, s, ok)
	}
	s = EditorSelection{Caret: 2, Anchor: 1}
	if v, ok = s.ApplyIMEWithOptions("a😀z", "", 0, 0, 256, IMEOptions{CommitPresent: true}); !ok || v != "az" || s.Caret != 1 || s.Anchor != 1 {
		t.Fatal(v, s, ok)
	}
}
