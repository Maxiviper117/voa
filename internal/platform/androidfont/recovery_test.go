package androidfont

import (
	"errors"
	"testing"

	"github.com/Maxiviper117/voa/style"
)

func TestNativeAxisRejectionWire(t *testing.T) {
	r := Request{Text: "ação 日本語", Size: 16, Family: "app:fixture", Variations: "wght=550"}
	for _, c := range []struct {
		r     Request
		b     []byte
		typed bool
	}{
		{r, []byte{0xA1}, true}, {r, []byte{0xA2}, false}, {r, []byte{0xA1, 0}, false},
		{Request{Text: r.Text, Size: r.Size, Family: r.Family}, []byte{0xA1}, false},
		{Request{Text: "\n", Size: r.Size, Family: r.Family, Variations: r.Variations}, []byte{0xA1}, false},
	} {
		_, e := decodeShapeResult(c.r, c.b)
		var rejection *style.FontAxisRejection
		if e == nil || errors.As(e, &rejection) != c.typed {
			t.Fatalf("unexpected classification: %v", e)
		}
		if c.typed && (rejection.Family != r.Family || rejection.Variations != r.Variations) {
			t.Fatal(rejection)
		}
	}
}
