package textdoc

import (
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestDocumentReplaceOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(91))
	ref := "Olá\n日本語\nالعربية\nlast\n"
	d, e := New(ref)
	if e != nil {
		t.Fatal(e)
	}
	insertions := []string{"", "é", "a\n界", "\n", "x", "مرحبا\nनमस्ते"}
	for step := range 2000 {
		lines := strings.Split(ref, "\n")
		a, b := rng.Intn(len(lines)), rng.Intn(len(lines))
		if a > b {
			a, b = b, a
		}
		bounds := func(s string) []int {
			p := []int{}
			for i := range s {
				p = append(p, i)
			}
			return append(p, len(s))
		}
		aa, bb := bounds(lines[a]), bounds(lines[b])
		lo, hi := aa[rng.Intn(len(aa))], bb[rng.Intn(len(bb))]
		if a == b && lo > hi {
			lo, hi = hi, lo
		}
		old := d.View(nil, 0, d.Len())
		add := insertions[rng.Intn(len(insertions))]
		startOffset, endOffset := lo, hi
		for i := 0; i < a; i++ {
			startOffset += len(lines[i]) + 1
		}
		for i := 0; i < b; i++ {
			endOffset += len(lines[i]) + 1
		}
		ref = ref[:startOffset] + add + ref[endOffset:]
		if e := d.Replace(Position{a, lo}, Position{b, hi}, add); e != nil {
			t.Fatal(step, e)
		}
		parts := strings.Split(ref, "\n")
		got := d.View(nil, 0, d.Len())
		if len(got) != len(parts) {
			t.Fatal("line count", step)
		}
		for i, p := range parts {
			if got[i].Text != p {
				t.Fatal("content", step, i, got[i], p)
			}
			if g, ok := d.LineAt(i); !ok || g != got[i] {
				t.Fatal("nth", step, i)
			}
		}
		for i := 0; i < a; i++ {
			if old[i] != got[i] {
				t.Fatal("changed untouched prefix")
			}
		}
		suffix := len(lines) - b - 1
		for i := range suffix {
			if old[b+1+i] != got[len(got)-suffix+i] {
				t.Fatal("changed untouched suffix")
			}
		}
		if got[a].ID != old[a].ID {
			t.Fatal("changed edited head ID")
		}
		if at := rng.Intn(len(parts)); !reflect.DeepEqual(d.View(nil, at, 3), got[at:min(at+3, len(got))]) {
			t.Fatal("viewport")
		}
	}
	d, e = New("é")
	if e != nil {
		t.Fatal(e)
	}
	old := d.View(nil, 0, 1)
	if e = d.Replace(Position{0, 1}, Position{0, 2}, "x"); e == nil || !reflect.DeepEqual(old, d.View(nil, 0, 1)) {
		t.Fatal("split codepoint or mutated invalid edit")
	}
}

func TestDocumentLayoutCache(t *testing.T) {
	d, _ := New("alpha\nbeta\ngamma\ndelta")
	cache := NewLayoutCache[int](3, 1024)
	calls := 0
	shape := func(s string) (int, error) { calls++; return len(s), nil }
	resolve := func(start, n int, epoch uint64) {
		for _, l := range d.View(nil, start, n) {
			v, e := cache.Resolve(l, epoch, shape)
			if e != nil || v != len(l.Text) {
				t.Fatal("layout mismatch")
			}
		}
	}
	resolve(0, 3, 1)
	if calls != 3 {
		t.Fatal(calls)
	}
	resolve(1, 3, 1)
	if calls != 4 {
		t.Fatal(calls)
	}
	if e := d.Replace(Position{1, 4}, Position{1, 4}, "!"); e != nil {
		t.Fatal(e)
	}
	// Touch edited line alone to leave enough cache for its neighbour.
	resolve(1, 1, 1)
	if calls != 5 {
		t.Fatal(calls)
	}
	resolve(2, 1, 1)
	if calls != 5 {
		t.Fatal("untouched line reshaped", calls)
	}
	resolve(2, 1, 2)
	if calls != 6 {
		t.Fatal("epoch ignored", calls)
	}
	if cache.Len() > 3 {
		t.Fatal("unbounded cache")
	}
}

func TestMillionLineDocument(t *testing.T) {
	if os.Getenv("VOA_TEXTDOC_MILLION") == "" {
		t.Skip("VOA_TEXTDOC_MILLION=1")
	}
	const n = 1_000_000
	before := time.Now()
	d, e := NewLines(n, func(i int) string { return fmt.Sprintf("Line %07d: Voa • multilingual document", i) })
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("built %d stable lines in %s", n, time.Since(before))
	rng := rand.New(rand.NewSource(3))
	view := make([]Line, 0, 32)
	cache := NewLayoutCache[int](256, 256*1024)
	calls := 0
	shape := func(s string) (int, error) { calls++; return len(s), nil }
	resolve := func(start int) {
		view = d.View(view[:0], start, 32)
		for _, line := range view {
			if _, e := cache.Resolve(line, 1, shape); e != nil {
				t.Fatal(e)
			}
		}
	}
	resolve(500_000)
	if calls != 32 {
		t.Fatal(calls)
	}
	resolve(500_001)
	if calls != 33 {
		t.Fatal("scroll should shape one line", calls)
	}
	edited, _ := d.LineAt(500_007)
	before = time.Now()
	if e = d.Replace(Position{500_007, len(edited.Text)}, Position{500_007, len(edited.Text)}, " edited"); e != nil {
		t.Fatal(e)
	}
	elapsed := time.Since(before)
	resolve(500_001)
	if calls != 34 {
		t.Fatal("edit should shape one line", calls)
	}
	before = time.Now()
	for range 10_000 {
		i := rng.Intn(n - 32)
		view = d.View(view[:0], i, 32)
		if len(view) != 32 {
			t.Fatal(len(view))
		}
	}
	t.Logf("32 visible layouts; one scroll + one edit changed only one each; edit=%s; 10,000 random 32-line jumps average=%s; bounded %d cached", elapsed, time.Since(before)/10000, cache.Len())
}
