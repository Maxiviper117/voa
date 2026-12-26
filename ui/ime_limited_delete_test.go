package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"strings"
	"testing"
)

func TestLimitedCroppedDeletion(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	v := s.State(strings.Repeat("😀", 1200))
	c := TextInput(s, "Cropped", v, ControlOptions{AllowIMESurrounding: true})
	f := NewFocusScope(Box("", c.Root), c)
	f.Focus(c, true)
	ctx := c.Root.BuildIMESurrounding()
	if ctx == nil || !ctx.Cropped {
		t.Fatal("expected cropped input")
	}
	gen, rev := c.Root.IMEGeneration, c.Root.IMERevision
	u := scene.IMEUpdate{ContextRevision: rev, RelativeDelete: scene.IMERelativeDelete{Unit: scene.IMEDeleteScalars, Before: 1}}
	if !f.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: gen, IMESerial: 1, IMEUpdate: u}) ||
		v.Peek() != strings.Repeat("😀", 1199) || c.Root.IMEGeneration != gen || c.Root.IMERevision != rev+1 {
		t.Fatal("cropped deletion failed")
	}
}
func TestLimitedRelativeDeletion(t *testing.T) {
	for _, tc := range []struct {
		name, text                  string
		caret, anchor               int
		unit                        scene.IMEDeleteUnit
		before, after               uint32
		want                        string
		wantCaret, wantAnchor       int
		reject, full, compose, veto bool
	}{
		{name: "both directions", text: "A😀BéC", caret: 2, anchor: 3, unit: scene.IMEDeleteUTF16, before: 2, after: 1, want: "ABC", wantCaret: 1, wantAnchor: 2},
		{name: "reversed", text: "A😀BéC", caret: 3, anchor: 2, unit: scene.IMEDeleteScalars, before: 1, after: 1, want: "ABC", wantCaret: 2, wantAnchor: 1},
		{name: "clamped", text: "A😀BéC", caret: 3, anchor: 2, unit: scene.IMEDeleteScalars, before: 999, after: 999, want: "B", wantCaret: 1, wantAnchor: 0},
		{name: "preedit retained", text: "A😀BéC", caret: 3, anchor: 2, unit: scene.IMEDeleteScalars, before: 1, after: 1, want: "ABC", wantCaret: 2, wantAnchor: 1, compose: true},
		{name: "split before", text: "A😀BéC", caret: 2, anchor: 3, unit: scene.IMEDeleteUTF16, before: 1, after: 1, want: "A😀BéC", wantCaret: 2, wantAnchor: 3, reject: true},
		{name: "split after", text: "A😀B", caret: 1, anchor: 1, unit: scene.IMEDeleteUTF16, after: 1, want: "A😀B", wantCaret: 1, wantAnchor: 1, reject: true},
		{name: "full document forbidden", text: "A😀B", caret: 3, anchor: 3, unit: scene.IMEDeleteUTF16, before: 1, want: "A😀B", wantCaret: 3, wantAnchor: 3, reject: true, full: true},
		{name: "policy veto", text: "A😀B", caret: 3, anchor: 3, unit: scene.IMEDeleteUTF16, before: 1, want: "A😀B", wantCaret: 3, wantAnchor: 3, reject: true, veto: true},
		{name: "no-op", text: "A", caret: 0, anchor: 0, unit: scene.IMEDeleteScalars, before: 5, want: "A", wantCaret: 0, wantAnchor: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewRuntime().Scope()
			defer s.Dispose()
			v := s.State(tc.text)
			opts := ControlOptions{AllowIMESurrounding: tc.full}
			if tc.veto {
				opts.BeforeAction = func(d *behavior.ChangeDetails) { d.Cancel() }
			}
			c := TextInput(s, "Private", v, opts)
			f := NewFocusScope(Box("", c.Root), c)
			f.Focus(c, true)
			// Explicitly set selection using the editor's actual controlled apply path.
			before := c.editor.snapshot()
			after := before
			after.selection.Caret, after.selection.Anchor = tc.caret, tc.anchor
			after.selection.Revision++
			if !c.editor.applyIME(before, after) {
				t.Fatal("selection setup")
			}
			f.SyncIME()
			gen, rev := c.Root.IMEGeneration, c.Root.IMERevision
			serial := uint64(1)
			if tc.compose {
				if !f.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: gen, IMESerial: serial, IMEUpdate: scene.IMEUpdate{ContextRevision: rev, Preedit: scene.IMEPreedit{Text: "日", CursorBegin: 3, CursorEnd: 3}}}) {
					t.Fatal("preedit")
				}
				serial++
				rev = c.Root.IMERevision
			}
			u := scene.IMEUpdate{ContextRevision: rev, RelativeDelete: scene.IMERelativeDelete{Unit: tc.unit, Before: tc.before, After: tc.after}}
			f.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: gen, IMESerial: serial, IMEUpdate: u})
			snap := c.editor.snapshot()
			if v.Peek() != tc.want || snap.selection.Caret != tc.wantCaret || snap.selection.Anchor != tc.wantAnchor {
				t.Fatal(v.Peek(), snap.selection)
			}
			if tc.reject {
				if c.Root.IMEGeneration == gen {
					t.Fatal("invalid edit receipt")
				}
			} else {
				if c.Root.IMEGeneration != gen || c.Root.IMERevision != rev+1 || c.Root.IMEAcceptedSerial != serial {
					t.Fatal("missing exact receipt")
				}
				if tc.compose && (c.Root.IMEPreedit == nil || c.Root.TextPresentation().Text != "A日C") {
					t.Fatal("composition lost", c.Root.TextPresentation())
				}
				if f.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: gen, IMESerial: serial + 1, IMEUpdate: u}) || v.Peek() != tc.want {
					t.Fatal("stale revision accepted")
				}
			}
		})
	}
}
