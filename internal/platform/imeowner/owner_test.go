package imeowner

import (
	"encoding/json"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/internal/textdoc"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func initial(text string, caret, anchor int) scene.IMEFocus {
	return scene.IMEFocus{Session: 7, Generation: 9, Revision: 1, Surrounding: scene.BuildIMESurrounding(text, caret, anchor)}
}
func checkView(t *testing.T, o *Owner, expected View) {
	t.Helper()
	v, ok := o.Query()
	if !ok || v != expected {
		t.Fatalf("got %+v (%v), want %+v", v, ok, expected)
	}
}
func receiptFor(t *testing.T, o *Owner) scene.IMEFocus {
	t.Helper()
	q := o.inflight
	if q == nil {
		t.Fatal("no in-flight update")
	}
	f := scene.IMEFocus{Session: o.focus.Session, Generation: o.focus.Generation, Revision: q.revision, AcceptedSerial: q.serial}
	if q.blind {
		return f
	}
	s := q.expected
	cr, ar := len([]rune(s.text[:s.caret])), len([]rune(s.text[:s.anchor]))
	f.Surrounding = scene.BuildIMESurrounding(s.text, cr, ar)
	if s.marked {
		p := scene.IMEPreedit{Anchored: true, MarkOnly: !s.ephemeral, EmptyComposition: s.ephemeral && s.preedit == "", AnchorStart: len([]rune(s.text[:s.lo])), AnchorEnd: len([]rune(s.text[:s.hi])), Text: s.preedit}
		if s.ephemeral {
			p.VisualSelection = scene.IMEByteSelection{Present: true, Cursor: s.vc, Anchor: s.va}
		}
		f.Preedit = &p
	}
	return f
}

type shadowReport struct {
	NestedBatch, SynchronousQuery, NoPrematureCommit, PreservedMark, QueuedBehindReceipt, StaleReceipt, ExactReceipt,
	RejectedReceipt, HalfSurrogate, ScalarDelete, PrivateQuery, CroppedRange, EmptyComposition, DisjointCocoa,
	PartialRemark, SurroundingDelete, GenerationRetired, QueryBoundaries, BlindReceipt, BarrierBeforeDispatch, BarrierWithoutReceipt bool
}

func TestIMEOwnerContract(t *testing.T) {
	var r shadowReport
	var o Owner
	f := initial("A😀BC", 4, 4)
	if o.Present(f) != Opened || !o.BeginBatch() || !o.BeginBatch() {
		t.Fatal("open")
	}
	if !o.SetComposingRegion(1, 3) {
		t.Fatal("mark")
	}
	checkView(t, &o, View{Text: "A😀BC", Cursor: 5, Anchor: 5, Marked: true, MarkStart: 1, MarkEnd: 3})
	r.PreservedMark = true
	if !o.SetComposingText("日本", 1) || !o.SetSelection(5, 4) {
		t.Fatal("compose/select")
	}
	checkView(t, &o, View{Text: "A日本BC", Cursor: 5, Anchor: 4, Marked: true, MarkStart: 1, MarkEnd: 3})
	if x, ok := o.SelectedText(); !ok || x != "C" {
		t.Fatal(x, ok)
	}
	r.SynchronousQuery = true
	if !o.EndBatch() {
		t.Fatal("end inner")
	}
	if _, ok := o.TakeUpdate(); ok {
		t.Fatal("sent during inner batch")
	}
	if !o.EndBatch() {
		t.Fatal("end outer")
	}
	e, ok := o.TakeUpdate()
	if !ok || e.IMEUpdate.HasCommit() || !e.IMEUpdate.Mark.Present || !e.IMEUpdate.VisualSelection.Present {
		t.Fatal(e, ok)
	}
	r.NestedBatch = true
	r.NoPrematureCommit = true
	first := receiptFor(t, &o)
	// Native owner queues another edit before rendering catches up.
	if !o.CommitText("é", 1) {
		t.Fatal("queued commit")
	}
	checkView(t, &o, View{Text: "AéBC", Cursor: 2, Anchor: 2})
	if _, ok := o.TakeUpdate(); ok {
		t.Fatal("second in flight")
	}
	r.QueuedBehindReceipt = true
	if o.Present(f) != Ignored {
		t.Fatal("stale frame")
	}
	r.StaleReceipt = true
	if o.Present(first) != Acknowledged {
		t.Fatal("exact first receipt")
	}
	checkView(t, &o, View{Text: "AéBC", Cursor: 2, Anchor: 2})
	e, ok = o.TakeUpdate()
	if !ok || !e.IMEUpdate.HasCommit() || e.IMEUpdate.Replace.Start != 1 || e.IMEUpdate.Replace.End != 5 || e.IMEUpdate.Commit != "é" || e.IMEUpdate.ContextRevision != 2 {
		t.Fatal(e, ok)
	}
	next := receiptFor(t, &o)
	if o.Present(next) != Acknowledged {
		t.Fatal("exact next receipt")
	}
	r.ExactReceipt = true
	if !o.CommitText("x", 1) {
		t.Fatal("pending")
	}
	if _, ok = o.TakeUpdate(); !ok {
		t.Fatal("send")
	}
	if !o.CommitText("queued", 1) {
		t.Fatal("queued")
	}
	bad := receiptFor(t, &o)
	bad.AcceptedSerial++
	bad.Surrounding = scene.BuildIMESurrounding("external", 8, 8)
	if o.Present(bad) != Reset {
		t.Fatal("wrong receipt accepted")
	}
	checkView(t, &o, View{Text: "external", Cursor: 8, Anchor: 8})
	if _, ok = o.TakeUpdate(); ok {
		t.Fatal("replayed queued edit")
	}
	r.RejectedReceipt = true
	f = initial("A😀BC", 2, 2)
	f.Generation = 10
	o.Present(f)
	if o.DeleteSurroundingText(1, 0, false) || o.SetSelection(2, 2) {
		t.Fatal("half surrogate accepted")
	}
	checkView(t, &o, View{Text: "A😀BC", Cursor: 3, Anchor: 3})
	r.HalfSurrogate = true
	if x, ok := o.TextBeforeCursor(1); !ok || x != "" {
		t.Fatal("split read", x, ok)
	}
	if x, ok := o.TextBeforeCursor(2); !ok || x != "😀" {
		t.Fatal(x, ok)
	}
	if _, ok := o.TextRange(2, 1); ok {
		t.Fatal("invalid substring")
	}
	r.QueryBoundaries = true
	if !o.DeleteSurroundingText(1, 0, true) {
		t.Fatal("scalar deletion")
	}
	checkView(t, &o, View{Text: "ABC", Cursor: 1, Anchor: 1})
	r.ScalarDelete = true
	f = initial("A😀BC", 4, 4)
	f.Generation = 11
	o.Present(f)
	if !o.SetComposingRegion(1, 3) || !o.SetComposingText("", 1) {
		t.Fatal("empty compose")
	}
	checkView(t, &o, View{Text: "ABC", Cursor: 1, Anchor: 1, Marked: true, MarkStart: 1, MarkEnd: 1})
	e, ok = o.TakeUpdate()
	if !ok || !e.IMEUpdate.ExplicitEmptyPreedit || e.IMEUpdate.HasCommit() {
		t.Fatal(e, ok)
	}
	if o.Present(receiptFor(t, &o)) != Acknowledged || !o.FinishComposingText() {
		t.Fatal("finish")
	}
	e, ok = o.TakeUpdate()
	if !ok || !e.IMEUpdate.CommitPresent || e.IMEUpdate.Commit != "" || e.IMEUpdate.Replace.Start != 1 || e.IMEUpdate.Replace.End != 5 {
		t.Fatal(e, ok)
	}
	r.EmptyComposition = true
	f = initial("A😀BC", 4, 4)
	f.Generation = 12
	o.Present(f)
	range1 := [2]int{1, 2}
	if !o.SetMarkedText("日本", &range1, 0, 1) {
		t.Fatal("cocoa mark")
	}
	checkView(t, &o, View{Text: "A日本BC", Cursor: 2, Anchor: 1, Marked: true, MarkStart: 1, MarkEnd: 3})
	if !o.InsertText("é", &[2]int{1, 2}) {
		t.Fatal("cocoa insert")
	}
	checkView(t, &o, View{Text: "AéBC", Cursor: 2, Anchor: 2})
	r.DisjointCocoa = true
	f = initial("aXz", 3, 3)
	f.Generation = 13
	o.Present(f)
	if !o.SetComposingRegion(1, 2) || !o.SetComposingText("12", 1) || !o.SetComposingRegion(1, 2) {
		t.Fatal("partial remark")
	}
	checkView(t, &o, View{Text: "a12z", Cursor: 3, Anchor: 3, Marked: true, MarkStart: 1, MarkEnd: 2})
	if o.current.text != "aX2z" || !o.CommitText("Q", 1) {
		t.Fatal(o.current)
	}
	checkView(t, &o, View{Text: "aQ2z", Cursor: 2, Anchor: 2})
	r.PartialRemark = true
	f = initial("A😀B中C", 5, 5)
	f.Generation = 14
	o.Present(f)
	if !o.SetComposingRegion(1, 3) || !o.SetComposingText("xy", 1) || !o.DeleteSurroundingText(1, 1, false) {
		t.Fatal("delete around mark")
	}
	checkView(t, &o, View{Text: "xy中C", Cursor: 2, Anchor: 2, Marked: true, MarkStart: 0, MarkEnd: 2})
	if !o.CommitText("é", 1) {
		t.Fatal("commit")
	}
	checkView(t, &o, View{Text: "é中C", Cursor: 1, Anchor: 1})
	r.SurroundingDelete = true
	f = initial(strings.Repeat("😀", 1400), 700, 700)
	f.Generation = 15
	o.Present(f)
	if _, ok := o.Query(); ok || o.SetSelection(0, 0) || o.CommitText("x", 1) {
		t.Fatal("invented cropped document")
	}
	c, ok := o.Context()
	if !ok || !c.Cropped || c.OriginUTF16 == 0 || c.TotalUTF16 != 2800 {
		t.Fatal(c, ok)
	}
	r.CroppedRange = true
	private := scene.IMEFocus{Session: 7, Generation: 16, Revision: 1}
	o.Present(private)
	if _, ok := o.Query(); ok || o.CommitText("x", 1) || o.SetComposingRegion(0, 1) || o.QueuePrivate(scene.IMEUpdate{DeleteBefore: 1}) {
		t.Fatal("private query or range")
	}
	r.PrivateQuery = true
	caret := scene.AndroidCommitCaret(1)
	if !o.QueuePrivate(scene.IMEUpdate{Commit: "é", CommitCaret: &caret}) {
		t.Fatal("private simple commit")
	}
	// Caller cannot change queued caret after submitting.
	caret.Delta = 12
	e, ok = o.TakeUpdate()
	if !ok || e.IMEUpdate.CommitCaret.Delta != 0 || o.Present(receiptFor(t, &o)) != Acknowledged {
		t.Fatal("blind receipt")
	}
	r.BlindReceipt = true
	if o.Present(scene.IMEFocus{}) != Closed || o.Present(private) != Ignored {
		t.Fatal("retired context reopened")
	}
	r.GenerationRetired = true
	f = initial("abc", 3, 3)
	f.Generation = 17
	o.Present(f)
	if !o.CommitText("x", 1) {
		t.Fatal("pending")
	}
	e, ok = o.TakeUpdate()
	if !ok || o.ResumeAfterBarrier(e.IMEGeneration, e.IMESerial) != Ignored || o.MarkDispatched(e.IMEGeneration-1, e.IMESerial) {
		t.Fatal("premature rejection before dequeue")
	}
	r.BarrierBeforeDispatch = true
	if !o.MarkDispatched(e.IMEGeneration, e.IMESerial) || o.MarkDispatched(e.IMEGeneration, e.IMESerial) || !o.CommitText("queued", 1) {
		t.Fatal("dispatch/queue")
	}
	if o.ResumeAfterBarrier(e.IMEGeneration-1, e.IMESerial) != Ignored || o.ResumeAfterBarrier(e.IMEGeneration, e.IMESerial) != Reset {
		t.Fatal("missing exact receipt not retired")
	}
	checkView(t, &o, View{Text: "abc", Cursor: 3, Anchor: 3})
	if _, ok = o.TakeUpdate(); ok {
		t.Fatal("unconfirmed edit replayed")
	}
	if !o.CommitText("fresh", 1) {
		t.Fatal("fresh")
	}
	fresh, ok := o.TakeUpdate()
	if !ok || fresh.IMESerial <= e.IMESerial {
		t.Fatal("serial reused", fresh)
	}
	r.BarrierWithoutReceipt = true

	if dir := os.Getenv("VOA_IME_SHADOW_REPORT"); dir != "" {
		data, e := json.MarshalIndent(r, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "ime-shadow.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", r)
}

func TestIMEOwnerExactReceiptAndMalformed(t *testing.T) {
	var o Owner
	f := initial("😀a", 2, 2)
	o.Present(f)
	if !o.SetComposingText("é", 0) {
		t.Fatal("compose")
	}
	e, ok := o.TakeUpdate()
	if !ok || e.IMEUpdate.VisualSelection.Cursor != 5 {
		t.Fatal(e)
	}
	got := receiptFor(t, &o)
	if got.Preedit == nil {
		t.Fatal("missing mark")
	}
	got.Preedit.Text = "x" // matching identity but wrong state
	if o.Present(got) != Reset {
		t.Fatal("false receipt")
	}
	if _, ok = o.TakeUpdate(); ok {
		t.Fatal("retry")
	}
	// Same-generation/revision contradictory presentation retires rather
	// than silently admitting edits against a contradictory view.
	got.Surrounding = scene.BuildIMESurrounding("other", 5, 5)
	got.Preedit = nil
	if o.Present(got) != Reset || o.Present(got) != Ignored {
		t.Fatal("contradictory context")
	}
	// Full context read must prove complete origin and length.
	malformed := initial("abc", 3, 3)
	malformed.Generation = 10
	malformed.Surrounding.TotalUTF16 = 100
	o.Present(malformed)
	if _, ok := o.Query(); ok {
		t.Fatal("malformed native query")
	}
	if _, ok := o.Context(); ok {
		t.Fatal("malformed native context")
	}
	// Verify Unicode minimal diff never splits the surrogate or scalar.
	a, b, v := replacement("a😀b", "a😃b")
	if a != 1 || b != 5 || v != "😃" {
		t.Fatal(a, b, v)
	}
	if x, ok := textdoc.UTF16ToByte(v, 2); !ok || x != 4 {
		t.Fatal(x, ok)
	}
}

func TestIMEOwnerReMarkAllScalarBoundaries(t *testing.T) {
	for _, pre := range []string{"日本😀", "", "x"} {
		var seed Owner
		seed.Present(initial("a😀bc", 4, 4))
		if !seed.SetComposingRegion(1, 3) || !seed.SetComposingText(pre, 1) {
			t.Fatal("seed")
		}
		p := seed.current.projected()
		n, _ := textdoc.UTF16Length(p)
		for a := 0; a <= n; a++ {
			for b := a; b <= n; b++ {
				o := seed
				l, lo := textdoc.UTF16ToByte(p, a)
				h, hi := textdoc.UTF16ToByte(p, b)
				before := o.current
				good := o.SetComposingRegion(a, b)
				if !lo || !hi {
					if good || o.current != before {
						t.Fatal("partial scalar accepted", a, b)
					}
					continue
				}
				if !good || o.current.projected() != p || o.current.vc != before.vc || o.current.va != before.va {
					t.Fatal("remark changed visible text", pre, a, b, o.current)
				}
				if a != b {
					if !o.CommitText("Q", 1) || o.current.projected() != p[:l]+"Q"+p[h:] {
						t.Fatal("remark replacement not exact", pre, a, b, o.current)
					}
				}
			}
		}
	}
}
