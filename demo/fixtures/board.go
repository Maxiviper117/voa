// Package fixtures contains renderer benchmarks with private signal baselines.
package fixtures

import (
	"fmt"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/style"
	"github.com/Maxiviper117/voa/ui"
)

// pageSize limits the number of task rows shown at once.
const pageSize = 10

// taskRow owns the signals and retained view for a task ID.
type taskRow struct {
	ID                         int
	Title                      *ui.Signal[string]
	Done                       *ui.Signal[bool]
	Scope                      *ui.Scope
	Node, Input, Check, Status *ui.Node
}

// board manages the task collection, visible page, editing focus and repaint state.
type board struct {
	Runtime          *ui.Runtime
	Root, List, Page *ui.Node
	Rows             map[int]*taskRow
	Order, Visible   []int
	Focus            int
	Offset           int
	OpenOnly         bool
	dirty            map[int]bool
	structural       bool
	Built, Updates   int
}

// newBoard creates a board populated with the requested number of tasks.
func newBoard(total int) *board {
	b := &board{Runtime: ui.NewRuntime(), Rows: map[int]*taskRow{}, dirty: map[int]bool{}}
	for i := 1; i <= total; i++ {
		b.Add(i, organisms.TaskTitle(i), i%5 == 0)
	}
	b.List = ui.Box("gap-1")
	b.Page = ui.Text("", "text-xs font-mono text-slate-400")
	b.Root = organisms.TaskLayout(b.List, b.Page, func(name, cls string) *ui.Node {
		return ui.Button(name, cls, func() {
			switch name {
			case "All tasks":
				b.Filter(false)
			case "Open only":
				b.Filter(true)
			case "Previous":
				b.Scroll(-pageSize)
			case "Next":
				b.Scroll(pageSize)
			}
		})
	})
	b.Rebuild()
	return b
}

// Add creates a task with the supplied ID, title and completion state.
func (b *board) Add(id int, title string, done bool) {
	if b.Rows[id] != nil {
		panic("duplicate task")
	}
	s := b.Runtime.Scope()
	r := &taskRow{ID: id, Title: s.State(title), Done: s.State(done), Scope: s}
	r.Check = ui.Button("", "w-16 h-10 text-sm bg-slate-800 rounded-lg", func() { b.Toggle(id) })
	r.Input = ui.Editor("", "flex-1 h-10 text-sm rounded-lg px-3 border border-slate-700 bg-slate-950", false)
	r.Input.Action = func() { b.SetFocus(id) }
	r.Status = ui.Text("", "w-24 font-semibold text-sm text-slate-400")
	r.Node = ui.Box("h-12 flex-row items-center px-3 py-1 gap-3 rounded-lg bg-slate-900", r.Check, r.Input, r.Status)
	s.Effect(func(read ui.Read) {
		v := r.Title.Get(read)
		if r.Input.Label != v {
			r.Input.Label = v
			b.Updates++
			b.dirty[id] = true
		}
	})
	s.Effect(func(read ui.Read) {
		v := r.Done.Get(read)
		if v {
			r.Check.Label = "[x]"
			r.Status.Label = "Done"
			r.Status.Style.FG = namedColor("emerald-300")
		} else {
			r.Check.Label = "[ ]"
			r.Status.Label = "Open"
			r.Status.Style.FG = namedColor("slate-400")
		}
		b.Updates++
		b.dirty[id] = true
	})
	b.Rows[id] = r
	b.Order = append(b.Order, id)
	b.Built++
	if b.List != nil {
		b.Rebuild()
	}
}
func (b *board) candidates() []int {
	ids := make([]int, 0, len(b.Order))
	for _, id := range b.Order {
		if r := b.Rows[id]; r != nil && (!b.OpenOnly || !r.Done.Peek()) {
			ids = append(ids, id)
		}
	}
	return ids
}

// Rebuild recomputes the visible page using the current filter and offset.
func (b *board) Rebuild() {
	ids := b.candidates()
	if b.Offset < 0 {
		b.Offset = 0
	}
	if b.Offset >= len(ids) {
		b.Offset = max(0, len(ids)-pageSize)
	}
	b.Visible = append(b.Visible[:0], ids[b.Offset:min(len(ids), b.Offset+pageSize)]...)
	b.List.Children = b.List.Children[:0]
	focusVisible := false
	for _, id := range b.Visible {
		b.List.Children = append(b.List.Children, b.Rows[id].Node)
		if id == b.Focus {
			focusVisible = true
		}
	}
	if !focusVisible {
		b.SetFocus(0)
	}
	start := 0
	if len(ids) > 0 {
		start = b.Offset + 1
	}
	b.Page.Label = fmt.Sprintf("%d-%d of %d tasks", start, min(b.Offset+pageSize, len(ids)), len(ids))
	b.structural = true
}

// Filter switches between open tasks and all tasks and resets the scroll offset.
func (b *board) Filter(open bool) { b.OpenOnly = open; b.Offset = 0; b.Rebuild() }

// Scroll moves the visible window by a relative row count.
func (b *board) Scroll(step int) { b.Offset += step; b.Rebuild() }

// SetFocus selects a task for text editing by ID.
func (b *board) SetFocus(id int) {
	if id != 0 && b.Rows[id] == nil {
		return
	}
	if id == b.Focus {
		return
	}
	if r := b.Rows[b.Focus]; r != nil {
		r.Input.Style.Stroke = namedColor("slate-700")
		r.Input.Caret = -1
		b.dirty[r.ID] = true
	}
	b.Focus = id
	if r := b.Rows[id]; r != nil {
		r.Input.Style.Stroke = namedColor("indigo-400")
		r.Input.Caret = len([]rune(r.Title.Peek()))
		b.dirty[id] = true
	}
}

// Input inserts text at the focused task's caret.
func (b *board) Input(text string) {
	if r := b.Rows[b.Focus]; r != nil {
		orig, insert := []rune(r.Title.Peek()), []rune(text)
		if len(orig)+len(insert) > 80 {
			return
		}
		i := max(0, min(r.Input.Caret, len(orig)))
		result := append([]rune{}, orig[:i]...)
		result = append(result, insert...)
		result = append(result, orig[i:]...)
		r.Input.Caret = i + len(insert)
		r.Title.Set(string(result))
	}
}

// Backspace deletes text immediately before the focused caret.
func (b *board) Backspace() {
	if r := b.Rows[b.Focus]; r != nil {
		orig := []rune(r.Title.Peek())
		i := max(0, min(r.Input.Caret, len(orig)))
		if i > 0 {
			r.Input.Caret = i - 1
			r.Title.Set(string(append(orig[:i-1], orig[i:]...)))
		}
	}
}

// MoveCaret moves the insertion point within the focused title.
func (b *board) MoveCaret(delta int) {
	if r := b.Rows[b.Focus]; r != nil {
		r.Input.Caret = max(0, min(r.Input.Caret+delta, len([]rune(r.Title.Peek()))))
		b.dirty[r.ID] = true
	}
}

// Tab cycles editing focus through the visible tasks.
func (b *board) Tab() {
	if len(b.Visible) == 0 {
		return
	}
	for i, id := range b.Visible {
		if id == b.Focus {
			b.SetFocus(b.Visible[(i+1)%len(b.Visible)])
			return
		}
	}
	b.SetFocus(b.Visible[0])
}

// Toggle changes the completion state of a task.
func (b *board) Toggle(id int) {
	if r := b.Rows[id]; r != nil {
		r.Done.Set(!r.Done.Peek())
		if b.OpenOnly {
			b.Rebuild()
		}
	}
}

// Remove deletes a task and releases its row bindings.
func (b *board) Remove(id int) {
	if r := b.Rows[id]; r != nil {
		if b.Focus == id {
			b.SetFocus(0)
		}
		r.Scope.Dispose()
		delete(b.Rows, id)
		delete(b.dirty, id)
		for i, k := range b.Order {
			if k == id {
				b.Order = append(b.Order[:i], b.Order[i+1:]...)
				break
			}
		}
		b.Rebuild()
	}
}

// Damage returns and clears the full-redraw flag and dirty visible nodes.
func (b *board) Damage() (bool, []*ui.Node) {
	var nodes []*ui.Node
	for _, id := range b.Visible {
		if b.dirty[id] {
			nodes = append(nodes, b.Rows[id].Node)
		}
	}
	full := b.structural
	b.structural = false
	b.dirty = map[int]bool{}
	return full, nodes
}

// Close disposes the board and its task row scopes.
func (b *board) Close() {
	for _, r := range b.Rows {
		r.Scope.Dispose()
	}
}

// Move repositions a task in the ordered collection.
func (b *board) Move(id, index int) {
	if index < 0 || index >= len(b.Order) {
		return
	}
	pos := -1
	for i, k := range b.Order {
		if k == id {
			pos = i
			break
		}
	}
	if pos < 0 {
		return
	}
	if pos < index {
		copy(b.Order[pos:index], b.Order[pos+1:index+1])
	} else if pos > index {
		copy(b.Order[index+1:pos+1], b.Order[index:pos])
	}
	b.Order[index] = id
	b.Rebuild()
}

// BoardRoot returns the retained root used by native input dispatch.
func (b *board) BoardRoot() *ui.Node { return b.Root }

func namedColor(name string) ui.Color { c, _ := style.NamedColor(name); return c }
