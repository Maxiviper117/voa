package textdoc

import (
	"math"
	"testing"
	"unicode/utf16"
)

func TestUTF16ExactBoundaries(t *testing.T) {
	text := "A😀é🇵🇹Z"
	boundaries := map[int]int{0: 0, 1: 1, 3: 5, 4: 7, 6: 11, 8: 15, 9: 16}
	for u := 0; u <= 10; u++ {
		want, valid := boundaries[u]
		got, ok := UTF16ToByte(text, u)
		if ok != valid || ok && got != want {
			t.Fatal(u, got, ok, want, valid)
		}
		if ok {
			if reverse, ok := ByteToUTF16(text, got); !ok || reverse != u {
				t.Fatal(reverse, ok)
			}
		}
	}
	if _, _, ok := UTF16Range(text, 1, 1); ok {
		t.Fatal("split pair")
	}
	if _, _, ok := UTF16Range(text, math.MaxInt, 2); ok {
		t.Fatal("overflow")
	}
	if a, b, ok := UTF16Range(text, 4, 4); !ok || text[a:b] != "🇵🇹" {
		t.Fatal(a, b, ok)
	}
	if got, ok := DecodeUTF16Strict(utf16.Encode([]rune(text))); !ok || got != text {
		t.Fatal(got, ok)
	}
	for _, bad := range [][]uint16{{0xd800}, {0xdc00}, {0xd800, 65}, {0xd800, 0xd800}} {
		if s, ok := DecodeUTF16Strict(bad); ok || s != "" {
			t.Fatal(bad, s)
		}
	}
	if s, ok := DecodeUTF16Strict([]uint16{0xfffd}); !ok || s != "�" {
		t.Fatal("literal replacement character rejected")
	}
	if _, ok := UTF16Length("\xff"); ok {
		t.Fatal("malformed UTF-8")
	}
}

func TestUTF16RelativeCaret(t *testing.T) {
	s := "a😀z"
	for _, tc := range []struct {
		c    RelativeCaret
		want int
		ok   bool
	}{
		{RelativeCaret{Delta: 0}, 1, true}, {RelativeCaret{Delta: 1}, 0, false},
		{RelativeCaret{Delta: 2}, 2, true}, {RelativeCaret{FromEnd: true}, 2, true},
		{RelativeCaret{FromEnd: true, Delta: 1}, 3, true}, {RelativeCaret{Delta: math.MinInt}, 0, true},
		{RelativeCaret{FromEnd: true, Delta: math.MaxInt}, 3, true},
	} {
		got, ok := ResolveCaret(s, 1, 5, tc.c)
		if ok != tc.ok || ok && got != tc.want {
			t.Fatal(tc, got, ok)
		}
	}
}
