package scene

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type portableIMEReport struct {
	Preedit, Hidden, SurrogateRejected, Selection, UnitDeletion, ScalarDeletion, Replacement,
	DisjointRejected, RangeOverflow, CursorMode, EmptyCommit, WireRoundTrip, CorruptWire bool
}

func TestPortableIMEContract(t *testing.T) {
	var r portableIMEReport
	if p, ok := IMEPreeditFromUTF16("😀日", 2, 3); !ok || p.CursorBegin != 4 || p.CursorEnd != 7 {
		t.Fatal(p, ok)
	}
	r.Preedit = true
	if p, ok := IMEPreeditFromUTF16("😀", -1, -1); !ok || p.CursorBegin != -1 {
		t.Fatal(p, ok)
	}
	r.Hidden = true
	if _, ok := IMEPreeditFromUTF16("😀", 1, 2); ok {
		t.Fatal("split surrogate")
	}
	r.SurrogateRejected = true
	ctx := IMESurrounding{Text: "a😀é中z", Cursor: 5, Anchor: 7}
	if a, b, ok := ctx.UTF16Selection(); !ok || a != 3 || b != 4 {
		t.Fatal(a, b, ok)
	}
	r.Selection = true
	if a, b, ok := ctx.UTF16Deletion(2, 1); !ok || a != 4 || b != 3 {
		t.Fatal(a, b, ok)
	}
	if _, _, ok := ctx.UTF16Deletion(1, 0); ok {
		t.Fatal("partial surrogate delete")
	}
	r.UnitDeletion = true
	if a, b, ok := ctx.CodePointDeletion(1, 1); !ok || a != 4 || b != 3 {
		t.Fatal(a, b, ok)
	}
	r.ScalarDeletion = true
	if a, b, ok := ctx.UTF16Replacement(1, 4); !ok || a != 4 || b != 3 {
		t.Fatal(a, b, ok)
	}
	r.Replacement = true
	if _, _, ok := ctx.UTF16Replacement(0, 1); ok {
		t.Fatal("disjoint replacement")
	}
	r.DisjointRejected = true
	if _, _, ok := ctx.UTF16Deletion(1<<30, 0); ok {
		t.Fatal("oversized")
	}
	r.RangeOverflow = true
	a := AndroidCommitCaret(1)
	b := AndroidCommitCaret(0)
	c := AndroidCommitCaret(-2)
	if !a.FromEnd || a.Delta != 0 || b.FromEnd || b.Delta != 0 || c.Delta != -2 {
		t.Fatal(a, b, c)
	}
	r.CursorMode = true
	u := IMEUpdate{CommitPresent: true, CommitCaret: &b, Preedit: IMEPreedit{Text: "に", CursorBegin: 3, CursorEnd: 3}}
	if !u.Valid() || !u.HasCommit() || (IMEUpdate{}).HasCommit() {
		t.Fatal(u)
	}
	r.EmptyCommit = true
	payload, wire, ok := EncodeIMEUpdate(u)
	if !ok || !reflect.DeepEqual(DecodeIMEUpdate(payload, wire), u) {
		t.Fatal(payload, wire)
	}
	r.WireRoundTrip = true
	wire.CommitSize = 999
	if v := DecodeIMEUpdate(payload, wire); v.Valid() {
		t.Fatal("corrupt wire accepted")
	}
	r.CorruptWire = true
	if out := os.Getenv("VOA_PORTABLE_IME_REPORT"); out != "" {
		data, e := json.MarshalIndent(r, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(out, "portable-ime.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", r)
}

// TestRelativeDeleteValidation rejects ambiguous merges and unsupported C FIFO serialization.
func TestRelativeDeleteValidation(t *testing.T) {
	u := IMEUpdate{ContextRevision: 2, RelativeDelete: IMERelativeDelete{Unit: IMEDeleteUTF16, Before: 2, After: 1}}
	if !u.Valid() {
		t.Fatal("valid relative deletion")
	}
	if _, _, ok := EncodeIMEUpdate(u); ok {
		t.Fatal("desktop FIFO silently discarded relative deletion")
	}
	for _, mut := range []func(*IMEUpdate){
		func(a *IMEUpdate) { a.ContextRevision = 0 },
		func(a *IMEUpdate) { a.RelativeDelete.Unit = 99 },
		func(a *IMEUpdate) { a.RelativeDelete.Unit = IMEDeleteNone },
		func(a *IMEUpdate) { a.RelativeDelete.Before = MaxClipboardBytes + 1 },
		func(a *IMEUpdate) { a.DeleteBefore = 1 },
		func(a *IMEUpdate) { a.CommitPresent = true },
		func(a *IMEUpdate) { a.Commit = "x" },
		func(a *IMEUpdate) { a.Replace = IMEByteRange{Present: true, End: 1} },
		func(a *IMEUpdate) { a.Preedit = IMEPreedit{Text: "x"} },
		func(a *IMEUpdate) { a.Selection = IMEByteSelection{Present: true} },
	} {
		v := u
		mut(&v)
		if v.Valid() {
			t.Fatal("ambiguous relative deletion", v)
		}
	}
}
