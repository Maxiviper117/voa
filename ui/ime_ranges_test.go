package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
)

type imeRangeReport struct {
	MarkSelectionIndependent, MarkProjection, ExactCommit, RevisionReceipt, StaleRevision,
	HalfSurrogate, ExplicitEmpty, DirectedSelection, AtomicSuccessor, FocusHandoff,
	PrivateRange, PolicyVeto, EmptyMark, SnapshotBounds, AnchoredProjection bool
}

func TestIMERangeContract(t *testing.T) {
	var r imeRangeReport
	s := NewRuntime().Scope()
	defer s.Dispose()
	v := s.State("A😀BC")
	c := TextInput(s, "Input", v, ControlOptions{AllowIMESurrounding: true})
	o := TextInput(s, "Other", s.State("other"), ControlOptions{})
	f := NewFocusScope(Box("", c.Root, o.Root), c, o)
	f.Focus(c, true)
	gen := c.Root.IMEGeneration
	rev := c.Root.IMERevision
	ctx := c.Root.BuildIMESurrounding()
	mark, ok := ctx.UTF16ExplicitRange(1, 2)
	if !ok || mark.Start != 1 || mark.End != 5 {
		t.Fatal(mark, ok)
	}
	if _, ok := ctx.UTF16ExplicitRange(2, 1); ok {
		t.Fatal("split surrogate")
	}
	r.HalfSurrogate = true
	serial := uint64(0)
	send := func(u scene.IMEUpdate) bool {
		serial++
		return f.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: c.Root.IMEGeneration, IMESerial: serial, IMEUpdate: u})
	}
	current := func() uint64 { return c.Root.IMERevision }
	if !send(scene.IMEUpdate{ContextRevision: rev, Mark: mark}) {
		t.Fatal("mark not admitted")
	}
	if v.Peek() != "A😀BC" || c.Root.Caret != 4 || c.Root.SelectionStart != 4 || c.Root.SelectionEnd != 4 {
		t.Fatal("mark changed selection", v.Peek(), c.Root.Caret)
	}
	r.MarkSelectionIndependent = true
	pre := c.Root.TextPresentation()
	if pre.Text != "A😀BC" || pre.PreeditStart != 1 || pre.PreeditEnd != 2 || pre.Caret != 4 {
		t.Fatal(pre)
	}
	tree, e := scene.MountScene(scene.ExportTree(c.Root, nil), nil)
	if e != nil || tree.Root.TextPresentation() != pre || tree.Root.IMERevision != current() {
		t.Fatal(tree, e)
	}
	r.MarkProjection = true
	if c.Root.IMEGeneration != gen || current() != rev+1 {
		t.Fatal("mark receipt")
	}
	if send(scene.IMEUpdate{ContextRevision: rev, Commit: "stale"}) || v.Peek() != "A😀BC" || c.Root.IMEPreedit == nil {
		t.Fatal("stale range overwrote active mark")
	}
	r.StaleRevision = true
	caret := scene.AndroidCommitCaret(1)
	rev = current()
	if !send(scene.IMEUpdate{ContextRevision: rev, Commit: "é", CommitCaret: &caret}) || v.Peek() != "AéBC" || c.Root.Caret != 2 || c.Root.IMEPreedit != nil {
		t.Fatal("marked range commit", v.Peek(), c.Root.TextPresentation())
	}
	r.ExactCommit = true
	if c.Root.IMEGeneration != gen || current() != rev+1 {
		t.Fatal("exact edit receipt")
	}
	r.RevisionReceipt = true
	// Explicit range, independent of both selection and any composing range.
	ctx = c.Root.BuildIMESurrounding()
	explicit, ok := ctx.UTF16ExplicitRange(0, 1)
	if !ok || !send(scene.IMEUpdate{ContextRevision: current(), CommitPresent: true, Replace: explicit}) || v.Peek() != "éBC" || c.Root.Caret != 0 {
		t.Fatal(v.Peek(), c.Root.Caret)
	}
	r.ExplicitEmpty = true
	ctx = c.Root.BuildIMESurrounding()
	sel, ok := ctx.UTF16ExplicitSelection(0, 3)
	if !ok || !send(scene.IMEUpdate{ContextRevision: current(), Selection: sel}) || c.editor.snapshot().selection.Caret != 0 || c.editor.snapshot().selection.Anchor != 3 || v.Peek() != "éBC" {
		t.Fatal(c.editor.snapshot())
	}
	r.DirectedSelection = true
	// Reject invalid resulting mark before applying the preceding commit.
	gen = c.Root.IMEGeneration
	before := c.editor.snapshot()
	if !send(scene.IMEUpdate{ContextRevision: current(), Commit: "😀", Mark: scene.IMEByteRange{Present: true, Start: 1, End: 4}}) || v.Peek() != before.value || c.Root.Caret != before.selection.Caret || c.Root.IMEGeneration == gen {
		t.Fatal("partial commit")
	}
	r.AtomicSuccessor = true
	// Valid successor mark plus ephemeral string replaces independently of
	// the latent selection, including a reversed selection.
	ctx = c.Root.BuildIMESurrounding()
	mark, ok = ctx.UTF16ExplicitRange(1, 1)
	if !ok || !send(scene.IMEUpdate{ContextRevision: current(), Mark: mark, Preedit: scene.IMEPreedit{Text: "日本", CursorBegin: 6, CursorEnd: 6}}) {
		t.Fatal(mark, ok)
	}
	pre = c.Root.TextPresentation()
	if pre.Text != "é日本C" || pre.PreeditStart != 1 || pre.PreeditEnd != 3 || v.Peek() != "éBC" {
		t.Fatal(pre, v.Peek())
	}
	r.AnchoredProjection = true
	snap := scene.ExportTree(c.Root, nil)
	snap.IMEPreedit.AnchorEnd = 10000
	if _, e := scene.MountScene(snap, nil); e == nil {
		t.Fatal("invalid projection mounted")
	}
	r.SnapshotBounds = true
	// Zero-length region finishes composing, not a new latent insertion target.
	ctx = c.Root.BuildIMESurrounding()
	mark, ok = ctx.UTF16ExplicitRange(0, 0)
	if !ok || !send(scene.IMEUpdate{ContextRevision: current(), Mark: mark}) || c.Root.IMEPreedit != nil {
		t.Fatal("empty region did not finish")
	}
	r.EmptyMark = true
	gen, rev = c.Root.IMEGeneration, current()
	f.Focus(o, true)
	f.Focus(c, true)
	if f.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: gen, IMESerial: serial + 1, IMEUpdate: scene.IMEUpdate{ContextRevision: rev, Commit: "old"}}) || v.Peek() != "éBC" {
		t.Fatal("retired generation modified model")
	}
	r.FocusHandoff = true
	secret := s.State("private")
	private := TextInput(s, "Private", secret, ControlOptions{})
	ff := NewFocusScope(Box("", private.Root), private)
	ff.Focus(private, true)
	if !ff.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: private.Root.IMEGeneration, IMESerial: 1, IMEUpdate: scene.IMEUpdate{ContextRevision: private.Root.IMERevision, Commit: "x", Replace: scene.IMEByteRange{Present: true, Start: 0, End: 1}}}) || secret.Peek() != "private" || private.Root.IMEPreedit != nil {
		t.Fatal("private range accepted")
	}
	r.PrivateRange = true
	w := s.State("A😀BC")
	veto := TextInput(s, "Veto", w, ControlOptions{AllowIMESurrounding: true, BeforeAction: func(d *behavior.ChangeDetails) { d.Cancel() }})
	ff = NewFocusScope(Box("", veto.Root), veto)
	ff.Focus(veto, true)
	mark, _ = veto.Root.BuildIMESurrounding().UTF16ExplicitRange(1, 2)
	ff.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: veto.Root.IMEGeneration, IMESerial: 1, IMEUpdate: scene.IMEUpdate{ContextRevision: veto.Root.IMERevision, Mark: mark}})
	gen = veto.Root.IMEGeneration
	ff.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: gen, IMESerial: 2, IMEUpdate: scene.IMEUpdate{ContextRevision: veto.Root.IMERevision, Commit: "x"}})
	if w.Peek() != "A😀BC" || veto.Root.IMEGeneration == gen || veto.Root.IMEPreedit != nil {
		t.Fatal("veto bypass")
	}
	r.PolicyVeto = true
	if out := os.Getenv("VOA_IME_RANGE_REPORT"); out != "" {
		data, e := json.MarshalIndent(r, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(out, "ime-ranges.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", r)
}

func TestIMEExplicitContextValidation(t *testing.T) {
	// On a large document a context window is not the full document.
	text := strings.Repeat("😀", 1500) + "target" + strings.Repeat("é", 1500)
	ctx := scene.BuildIMESurrounding(text, 1506, 1500)
	if ctx == nil || len(ctx.Text) > 4000 || ctx.Text == text {
		t.Fatal(ctx)
	}
	a, b, ok := ctx.ResolveOffsets(text, 1506, 1500, ctx.Anchor, ctx.Cursor)
	if !ok || a != 1500 || b != 1506 {
		t.Fatal(a, b, ok)
	}
	if _, _, ok := ctx.ResolveOffsets(text, 1506, 1501, ctx.Anchor, ctx.Cursor); ok {
		t.Fatal("unoffered selection")
	}
	if _, _, ok := ctx.ResolveOffsets(strings.Replace(text, "target", "change", 1), 1506, 1500, ctx.Anchor, ctx.Cursor); ok {
		t.Fatal("unoffered text")
	}
	u := scene.IMEUpdate{ContextRevision: 1, Commit: "x", Replace: scene.IMEByteRange{Present: true, Start: 1, End: 2}}
	payload, wire, ok := scene.EncodeIMEUpdate(u)
	if !ok || !scene.DecodeIMEUpdate(payload, wire).Valid() {
		t.Fatal(wire)
	}
	wire.RangeFlags = 32
	if scene.DecodeIMEUpdate(payload, wire).Valid() {
		t.Fatal("unknown flags")
	}
	u.ContextRevision = 0
	if u.Valid() {
		t.Fatal("unrevisioned explicit range")
	}
	u.ContextRevision = 1
	u.DeleteBefore = 1
	if u.Valid() {
		t.Fatal("ambiguous replacement")
	}
}
