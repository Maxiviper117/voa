package behavior

import (
	"reflect"
	"testing"
)

func TestInputHistory(t *testing.T) {
	h := NewInputHistory(2)
	h.Push("one")
	h.Push("two")
	h.Push("three")
	if !reflect.DeepEqual(h.Entries(), []string{"two", "three"}) || h.Push("three") {
		t.Fatal(h.Entries())
	}
	if got, ok := h.Previous("draft"); got != "three" || !ok {
		t.Fatal(got, ok)
	}
	if got, ok := h.Previous("ignored"); got != "two" || !ok {
		t.Fatal(got, ok)
	}
	if got, ok := h.Next(); got != "three" || !ok {
		t.Fatal(got, ok)
	}
	if got, ok := h.Next(); got != "draft" || !ok {
		t.Fatal(got, ok)
	}
	if _, ok := h.Next(); ok {
		t.Fatal("past history")
	}
}
func TestTextInputLocale(t *testing.T) {
	if !IsTypeaheadKey(TextKey{Text: "Olá"}) || IsTypeaheadKey(TextKey{Text: "a", Ctrl: true}) || IsTypeaheadKey(TextKey{Text: "a", Composing: true}) || !IsComposing(TextKey{Composing: true}) || IsTypeaheadKey(TextKey{Text: "\n"}) {
		t.Fatal("input filtering")
	}
	if LabelOf("", " Visible ", "fall") != "Visible" || LabelOf("A", "B", "C") != "A" {
		t.Fatal("label")
	}
	if ToLocale("zh_hant_tw") != "zh-Hant-TW" || ToLocale("pt_PT.UTF-8") != "pt-PT" || ToLocale("??") != "" || UserLocale([]string{"C", "en_ZA"}, "pt") != "en-ZA" || PageLocale("", "pt-PT", "en") != "pt-PT" {
		t.Fatal("locale")
	}
}
func TestFuzzyMatch(t *testing.T) {
	a, ok := FuzzyScore("bc", "bc")
	b, ok2 := FuzzyScore("bc", "a_b_c")
	if !ok || !ok2 || a <= b {
		t.Fatal("ranking", a, b)
	}
	if _, ok := FuzzyScore("ca", "abc"); ok {
		t.Fatal("bad match")
	}
	if got := MatchRanges("é界", "Éx界!"); !reflect.DeepEqual(got, []RuneRange{{0, 1}, {2, 3}}) {
		t.Fatal(got)
	}
	if got := MatchSegments("é界", "Éx界!"); !reflect.DeepEqual(got, []MatchSegment{{"É", true}, {"x", false}, {"界", true}, {"!", false}}) {
		t.Fatal(got)
	}
	if got := MatchSegments("", "abc"); !reflect.DeepEqual(got, []MatchSegment{{"abc", false}}) {
		t.Fatal(got)
	}
}
