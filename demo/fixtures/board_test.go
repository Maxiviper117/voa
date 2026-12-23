package fixtures

import "github.com/Maxiviper117/voa/ui"

import "testing"

func TestBoardStableKeysAndDamage(t *testing.T) {
	b := newBoard(1000)
	defer b.Close()
	b.Root.Layout(ui.Rect{X: 0, Y: 0, W: 1160, H: 820})
	b.Damage()
	ptr := b.Rows[3].Node
	before := b.Built
	b.SetFocus(3)
	b.Damage()
	updates := b.Updates
	b.Input(" new")
	full, dirty := b.Damage()
	if full || len(dirty) != 1 || dirty[0] != ptr || b.Updates != updates+1 || b.Built != before {
		t.Fatal("edit touched unrelated rows")
	}
	b.Move(3, 5)
	if b.Rows[3].Node != ptr || b.Focus != 3 {
		t.Fatal("reorder lost selection")
	}
	b.Filter(true)
	if b.Focus != 3 {
		t.Fatal("surviving focus lost")
	}
	b.Toggle(3)
	if b.Focus != 0 {
		t.Fatal("removed filtered focus persisted")
	}
	b.Filter(false)
	removed := b.Rows[1000]
	b.Remove(1000)
	defer func() {
		if recover() == nil {
			t.Fatal("removed row scope remained live")
		}
	}()
	removed.Title.Peek()
}
func TestBoardKeyboard(t *testing.T) {
	b := newBoard(1000)
	defer b.Close()
	b.Tab()
	if b.Focus != 1 {
		t.Fatal("no first focus")
	}
	b.Tab()
	if b.Focus != 2 {
		t.Fatal("tab")
	}
	orig := b.Rows[2].Title.Peek()
	b.Input("é")
	b.Backspace()
	if b.Rows[2].Title.Peek() != orig {
		t.Fatal("UTF-8 edit")
	}
}
