package unified

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/ui"
)

// Mailbox transfers the latest scene from the app to the render thread.
type Mailbox = runtime.Mailbox

// Event identifies an action targeted against a presented scene.
type Event = runtime.Event

// Queue buffers targeted input for the app thread.
type Queue = runtime.Queue

// NewQueue creates a bounded queue for input events.
func NewQueue(capacity int) *Queue { return runtime.NewQueue(capacity) }

// App owns the task board and tracks scene revisions and input identities.
type App struct {
	Board                         *ui.Board
	Mail                          *Mailbox
	Revision, FocusToken, LastSeq uint64
	Epoch                         map[int]uint64
	Width, Height                 int
}

// NewApp creates an application that publishes scenes to mail.
func NewApp(mail *Mailbox) *App {
	a := &App{Board: ui.NewBoard(1000), Mail: mail, Epoch: map[int]uint64{}, Width: 1160, Height: 820}
	for id := range a.Board.Rows {
		a.Epoch[id] = 1
	}
	return a
}

// Close releases the task board's reactive resources.
func (a *App) Close() { a.Board.Close() }
func (a *App) visible(id int) bool {
	for _, v := range a.Board.Visible {
		if v == id {
			return true
		}
	}
	return false
}
func (a *App) ref(id int) ui.KeyRef {
	if id == 0 {
		return ui.KeyRef{}
	}
	return ui.KeyRef{ID: id, Epoch: a.Epoch[id]}
}

// Publish exports the current board and sends a scene revision to the mailbox.
func (a *App) Publish() error {
	a.Revision++
	tags := map[*ui.Node]ui.Binding{}
	for _, id := range a.Board.Visible {
		r := a.Board.Rows[id]
		ref := a.ref(id)
		key := fmt.Sprintf("task:%d:%d", id, ref.Epoch)
		tags[r.Node] = ui.Binding{Key: key, Row: true, Target: ref}
		tags[r.Check] = ui.Binding{Action: "toggle", Target: ref}
		tags[r.Input] = ui.Binding{Action: "focus", Target: ref}
	}
	for _, name := range []string{"All tasks", "Open only", "Previous", "Next"} {
		n := a.Board.Root.Find(name)
		if n != nil {
			tags[n] = ui.Binding{Action: name}
		}
	}
	return a.Mail.Publish(ui.Scene{Revision: a.Revision, Width: a.Width, Height: a.Height, Focus: a.ref(a.Board.Focus), FocusToken: a.FocusToken, Root: ui.ExportTree(a.Board.Root, tags)})
}

// WithFocusGuard updates the focus token if fn changes the identity of the focused row.
func (a *App) WithFocusGuard(fn func()) {
	before := a.ref(a.Board.Focus)
	fn()
	if a.ref(a.Board.Focus) != before {
		a.FocusToken++
	}
}

// Handle validates a targeted event and reports whether it was accepted and why.
func (a *App) Handle(e Event) (bool, string) {
	if e.Seq <= a.LastSeq {
		return false, "duplicate sequence"
	}
	a.LastSeq = e.Seq
	if e.Revision == 0 || e.Revision > a.Revision {
		return false, "unknown displayed revision"
	}
	var reason string
	a.WithFocusGuard(func() {
		switch e.Kind {
		case "All tasks":
			a.Board.Filter(false)
		case "Open only":
			a.Board.Filter(true)
		case "Previous":
			a.Board.Scroll(-ui.PageSize)
		case "Next":
			a.Board.Scroll(ui.PageSize)
		case "focus", "toggle", "text", "backspace", "left", "right":
			if a.Board.Rows[e.Target.ID] == nil || !a.visible(e.Target.ID) || a.ref(e.Target.ID) != e.Target {
				reason = "obsolete or hidden target"
				return
			}
			if e.Kind != "focus" && e.Kind != "toggle" && (a.ref(a.Board.Focus) != e.Target || a.FocusToken != e.FocusToken) {
				reason = "stale focus token"
				return
			}
			switch e.Kind {
			case "focus":
				a.Board.SetFocus(e.Target.ID)
			case "toggle":
				a.Board.Toggle(e.Target.ID)
			case "text":
				a.Board.Input(e.Text)
			case "backspace":
				a.Board.Backspace()
			case "left":
				a.Board.MoveCaret(-1)
			case "right":
				a.Board.MoveCaret(1)
			}
		default:
			reason = "unknown action"
		}
	})
	if reason != "" {
		return false, reason
	}
	if err := a.Publish(); err != nil {
		panic(err)
	}
	return true, "accepted"
}

// Move reorders an existing task while retaining its identity.
func (a *App) Move(id, index int) {
	a.WithFocusGuard(func() { a.Board.Move(id, index) })
	if e := a.Publish(); e != nil {
		panic(e)
	}
}

// Recreate replaces a task under the same ID with a new identity epoch.
func (a *App) Recreate(id int) {
	a.WithFocusGuard(func() {
		a.Board.Remove(id)
		a.Epoch[id]++
		a.Board.Add(id, fmt.Sprintf("Recreated task %d", id), false)
		a.Board.Move(id, 2)
	})
	if e := a.Publish(); e != nil {
		panic(e)
	}
}

// Resize updates the application viewport for subsequent scenes.
func (a *App) Resize(w, h int) {
	a.Width = w
	a.Height = h
	if e := a.Publish(); e != nil {
		panic(e)
	}
}
