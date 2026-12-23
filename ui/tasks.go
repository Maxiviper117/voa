package ui

import (
	"fmt"
)

// PageSize limits the number of task rows shown at once.
const PageSize = 10

// TaskRow owns the signals and retained view for a task ID.
type TaskRow struct {
	ID                         int
	Title                      *Signal[string]
	Done                       *Signal[bool]
	Scope                      *Scope
	Node, Input, Check, Status *Node
}

// Board manages the task collection, visible page, editing focus and repaint state.
type Board struct {
	Runtime          *Runtime
	Root, List, Page *Node
	Rows             map[int]*TaskRow
	Order, Visible   []int
	Focus            int
	Offset           int
	OpenOnly         bool
	dirty            map[int]bool
	structural       bool
	Built, Updates   int
}

// NewBoard creates a board populated with the requested number of tasks.
func NewBoard(total int) *Board {
	b := &Board{Runtime: NewRuntime(), Rows: map[int]*TaskRow{}, dirty: map[int]bool{}}
	titles := []string{"Design signals lifecycle", "Add retained native view tree", "Verify keyed list reconciliation", "Measure dirty rectangle uploads", "Implement keyboard focus", "Test cancellation and cleanup", "Design GPU composition path", "Build utility class parser", "Capture real native screen", "Write regression tests"}
	for i := 1; i <= total; i++ {
		name := fmt.Sprintf("Task %04d", i)
		if i <= len(titles) {
			name = titles[i-1]
		}
		b.Add(i, name, i%5 == 0)
	}
	b.List = Box("gap-1")
	b.Page = Text("", "text-xs font-mono text-slate-400")
	side := Box("w-52 p-6 bg-slate-900 gap-6", Text("Voa", "text-2xl font-bold"), Text("TASK MANAGER", "text-xs font-mono text-indigo-300"),
		Box("bg-slate-800 p-3 rounded-xl", Text("Workspace", "text-base font-semibold")), Text("1,000 retained keys", "text-sm text-slate-400"), Box("flex-1"), Text("Native rendering", "text-sm text-emerald-300"), Text("Go / SDL2", "text-xs font-mono text-slate-400"))
	header := Box("flex-row items-center justify-between h-16", Box("gap-1", Text("Task workspace", "text-3xl font-bold"), Text("Edit a title, check a task or filter the keyed list.", "text-sm text-slate-400")), Box("bg-slate-800 rounded-full px-4 py-2", Text("1,000 ROW FIXTURE", "text-xs font-mono text-indigo-300")))
	toolbar := Box("flex-row gap-3 h-10 items-center", Button("All tasks", "w-28 h-9 bg-indigo-600 rounded-lg font-semibold text-sm", func() { b.Filter(false) }), Button("Open only", "w-28 h-9 bg-slate-800 rounded-lg text-sm font-semibold", func() { b.Filter(true) }), Box("flex-1"), Button("Previous", "w-24 h-9 bg-slate-800 rounded-lg text-sm", func() { b.Scroll(-PageSize) }), Button("Next", "w-20 h-9 bg-slate-800 rounded-lg text-sm", func() { b.Scroll(PageSize) }))
	cols := Box("flex-row items-center gap-3 h-8 px-3", Text("DONE", "w-16 text-xs font-semibold text-slate-400"), Text("TASK / EDITABLE NAME", "flex-1 text-xs font-semibold text-slate-400"), Text("STATUS", "w-24 text-xs font-semibold text-slate-400"))
	body := Box("flex-1 bg-slate-950 p-6 gap-4", header, toolbar, cols, b.List, Box("flex-row justify-between items-center h-8", b.Page, Text("Tab: focus next / Backspace: edit", "text-xs text-slate-500")))
	b.Root = Box("flex-row bg-slate-950", side, body)
	b.Rebuild()
	return b
}

// Add creates a task with the supplied ID, title and completion state.
func (b *Board) Add(id int, title string, done bool) {
	if b.Rows[id] != nil {
		panic("duplicate task")
	}
	s := b.Runtime.Scope()
	r := &TaskRow{ID: id, Title: s.State(title), Done: s.State(done), Scope: s}
	r.Check = Button("", "w-16 h-10 text-sm bg-slate-800 rounded-lg", func() { b.Toggle(id) })
	r.Input = makeNode("input", "", "flex-1 h-10 text-sm rounded-lg px-3 border border-slate-700 bg-slate-950")
	r.Input.Action = func() { b.SetFocus(id) }
	r.Status = Text("", "w-24 font-semibold text-sm text-slate-400")
	r.Node = Box("h-12 flex-row items-center px-3 py-1 gap-3 rounded-lg bg-slate-900", r.Check, r.Input, r.Status)
	s.Effect(func(read Read) {
		v := r.Title.Get(read)
		if r.Input.Label != v {
			r.Input.Label = v
			b.Updates++
			b.dirty[id] = true
		}
	})
	s.Effect(func(read Read) {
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
func (b *Board) candidates() []int {
	ids := make([]int, 0, len(b.Order))
	for _, id := range b.Order {
		if r := b.Rows[id]; r != nil && (!b.OpenOnly || !r.Done.Peek()) {
			ids = append(ids, id)
		}
	}
	return ids
}

// Rebuild recomputes the visible page using the current filter and offset.
func (b *Board) Rebuild() {
	ids := b.candidates()
	if b.Offset < 0 {
		b.Offset = 0
	}
	if b.Offset >= len(ids) {
		b.Offset = max(0, len(ids)-PageSize)
	}
	b.Visible = append(b.Visible[:0], ids[b.Offset:min(len(ids), b.Offset+PageSize)]...)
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
	b.Page.Label = fmt.Sprintf("%d-%d of %d tasks", start, min(b.Offset+PageSize, len(ids)), len(ids))
	b.structural = true
}

// Filter switches between open tasks and all tasks and resets the scroll offset.
func (b *Board) Filter(open bool) { b.OpenOnly = open; b.Offset = 0; b.Rebuild() }

// Scroll moves the visible window by a relative row count.
func (b *Board) Scroll(step int) { b.Offset += step; b.Rebuild() }

// SetFocus selects a task for text editing by ID.
func (b *Board) SetFocus(id int) {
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
func (b *Board) Input(text string) {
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
func (b *Board) Backspace() {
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
func (b *Board) MoveCaret(delta int) {
	if r := b.Rows[b.Focus]; r != nil {
		r.Input.Caret = max(0, min(r.Input.Caret+delta, len([]rune(r.Title.Peek()))))
		b.dirty[r.ID] = true
	}
}

// Tab cycles editing focus through the visible tasks.
func (b *Board) Tab() {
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
func (b *Board) Toggle(id int) {
	if r := b.Rows[id]; r != nil {
		r.Done.Set(!r.Done.Peek())
		if b.OpenOnly {
			b.Rebuild()
		}
	}
}

// Remove deletes a task and releases its row bindings.
func (b *Board) Remove(id int) {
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
func (b *Board) Damage() (bool, []*Node) {
	var nodes []*Node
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
func (b *Board) Close() {
	for _, r := range b.Rows {
		r.Scope.Dispose()
	}
}

// Move repositions a task in the ordered collection.
func (b *Board) Move(id, index int) {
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
func (b *Board) BoardRoot() *Node { return b.Root }
