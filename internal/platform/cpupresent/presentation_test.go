package cpupresent

import (
	"errors"
	"image"
	"testing"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

func TestPortablePresentationContract(t *testing.T) {
	var p Presentation
	frame := ownraster.New(6, 4)
	calls := 0
	want := image.Rect(0, 0, 6, 4)
	callback := func(_ *ownraster.Surface, d []image.Rectangle) (int, error) {
		calls++
		if len(d) != 1 || d[0] != want {
			t.Fatalf("damage = %v want %v", d, want)
		}
		return UnknownTransfer, nil
	}
	if n, e := p.Submit(frame, nil, callback); e != nil || n != 24 || !p.Valid() {
		t.Fatal(n, e)
	}
	if n, e := p.Submit(frame, nil, callback); e != nil || n != 0 || calls != 1 {
		t.Fatal(n, e, calls)
	}
	want = image.Rect(1, 1, 3, 2)
	if n, e := p.Submit(frame, []image.Rectangle{want}, callback); e != nil || n != 2 {
		t.Fatal(n, e)
	}
	if _, e := p.Submit(frame, []image.Rectangle{want}, func(*ownraster.Surface, []image.Rectangle) (int, error) { return 0, ErrDeferred }); !errors.Is(e, ErrDeferred) || p.Valid() {
		t.Fatal(e)
	}
	want = image.Rect(0, 0, 6, 4)
	if n, e := p.Submit(frame, nil, callback); e != nil || n != 24 {
		t.Fatal(n, e)
	}
	if _, e := p.Submit(frame, []image.Rectangle{image.Rect(-1, 0, 1, 1)}, callback); e == nil || p.Valid() {
		t.Fatal("invalid rectangle accepted")
	}
	if _, e := p.Submit(frame, nil, func(*ownraster.Surface, []image.Rectangle) (int, error) { return 25, nil }); e == nil || p.Valid() {
		t.Fatal("invalid measured transfer")
	}
	if ValidDimensions(16384, 16384) || ValidDimensions(0, 4) || ValidDimensions(int(^uint(0)>>1), 4) {
		t.Fatal("invalid dimension")
	}
}
