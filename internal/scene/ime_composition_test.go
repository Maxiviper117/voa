package scene

import (
	"strings"
	"testing"
)

func TestIMEPreeditProjection(t *testing.T) {
	n := MakeNode("input", "aé中z", "w-64 h-10")
	n.Caret = 3
	n.SelectionStart = 2
	n.SelectionEnd = 3
	n.IMESession = 1
	n.IMEGeneration = 2
	n.IMEPreedit = &IMEPreedit{Text: "日本", CursorBegin: 0, CursorEnd: 3}
	p := n.TextPresentation()
	if p.Text != "aé日本z" || p.PreeditStart != 2 || p.PreeditEnd != 4 || p.SelectionStart != 2 || p.SelectionEnd != 3 || p.Caret != 3 || n.Label != "aé中z" {
		t.Fatal(p, n.Label)
	}
	n.IMEPreedit = &IMEPreedit{Text: "日本", CursorBegin: -1, CursorEnd: -1}
	p = n.TextPresentation()
	if p.Caret != -1 || p.CandidateCaret != 4 {
		t.Fatal(p)
	}
	snap := ExportTree(n, nil)
	n.IMEPreedit = nil
	tree, err := MountScene(snap, nil)
	if err != nil || tree.Root.TextPresentation().Text != "aé日本z" || tree.Root.Label != "aé中z" {
		t.Fatal(tree, err)
	}
	snap.IMEGeneration = 0
	if _, err = MountScene(snap, nil); err == nil {
		t.Fatal("unfocused preedit accepted")
	}
	if (IMEPreedit{Text: "é", CursorBegin: 1, CursorEnd: 2}).Valid() {
		t.Fatal("split UTF-8 cursor accepted")
	}
	if n.BuildIMESurrounding() != nil {
		t.Fatal("surrounding text disclosed by default")
	}
	n.AllowIMESurrounding = true
	ctx := n.BuildIMESurrounding()
	if ctx == nil || ctx.Text != "aé中z" || ctx.Cursor != 6 || ctx.Anchor != 3 {
		t.Fatal(ctx)
	}
	n.Label = strings.Repeat("日", 3000)
	n.Caret = 1500
	n.SelectionStart = 1500
	n.SelectionEnd = 1500
	ctx = n.BuildIMESurrounding()
	if ctx == nil || len(ctx.Text) > 4000 || !ByteBoundary(ctx.Text, ctx.Cursor) {
		t.Fatal("invalid bounded context")
	}
	n.SelectionStart = 0
	n.SelectionEnd = 3000
	n.Caret = 3000
	if n.BuildIMESurrounding() != nil {
		t.Fatal("oversized selection should omit context")
	}
}
