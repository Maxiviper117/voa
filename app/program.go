//go:build linux || (windows && amd64)

package app

import (
	"context"
	"fmt"
	"runtime"
	"time"

	engine "github.com/Maxiviper117/voa/internal/render"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/ui"
)

// None is the output of a root feature.
type None struct{}

// Window configures the program-owned native surface.
type Window struct {
	Title         string
	Width, Height int
	Renderer      ui.Renderer
}

// Program describes one root. Clone must isolate mutable fields. View and
// Update run on the app actor. Services run on cancellable worker contexts.
type Program[M, Msg any] struct {
	Window        Window
	Initial       M
	Clone         func(M) M
	Feature       Feature[M, Msg, None]
	View          func(*View[Msg], M) *ui.Node
	Project       func(*Projections[M]) func(*View[Msg], M) *ui.Node
	Service       Service[Msg]
	Init          []Command
	Fault         func(error)
	Failure       func(Request, Failure) Msg
	Scopes        func(M) Tree
	Subscriptions func(M) []Subscription
	Watch         Watch[Msg]
}

// View associates actions with immutable messages. Callbacks remain on the actor.
type View[Msg any] struct {
	bindings map[*ui.Node]ui.Binding
	actions  map[string]Msg
	identity map[string]identity
	focus    ui.KeyRef
	token    uint64
	edit     func(string, bool) Msg
}

// Action binds a stable semantic identifier. Change the identifier when a
// target is replaced. Native events always carry the displayed revision.
func (v *View[Msg]) Action(key string, node *ui.Node, msg Msg) *ui.Node {
	if _, dup := v.actions[key]; dup || key == "" || key == "text" || key == "backspace" {
		panic("invalid or duplicate action: " + key)
	}
	v.actions[key] = msg
	v.identity[key] = identity{}
	b := v.bindings[node]
	b.Action = key
	b.Key = key
	v.bindings[node] = b
	return node
}

type identity struct {
	owner Mount
	since uint64
}

// ActionAt associates input with an exact feature instance. Reusing a label
// on a remounted feature never transfers a pending click to the new instance.
func (v *View[Msg]) ActionAt(owner Mount, key string, node *ui.Node, msg Msg) *ui.Node {
	v.Action(key, node, msg)
	v.identity[key] = identity{owner: owner}
	return node
}

// Row marks a keyed, independently animated layout root.
func (v *View[Msg]) Row(key string, node *ui.Node) *ui.Node {
	b := v.bindings[node]
	b.Key = key
	b.Row = true
	v.bindings[node] = b
	return node
}

// Focus maps text and deletion to a typed message for a specific focus session.
func (v *View[Msg]) Focus(target ui.KeyRef, token uint64, edit func(text string, backspace bool) Msg) {
	v.focus = target
	v.token = token
	v.edit = edit
}

type actor[M, Msg any] struct {
	p           Program[M, Msg]
	model       M
	revision    uint64
	view        *View[Msg]
	mail        transport.Mailbox
	projections *Projections[M]
	input       *transport.Queue
	jobs        *scheduler[Msg]
	tree        Tree
	facts       []fact[Msg]
	fatal       chan error
}

func newActor[M, Msg any](ctx context.Context, p Program[M, Msg], capacity int) *actor[M, Msg] {
	return &actor[M, Msg]{fatal: make(chan error, 1), p: p, projections: newProjections[M](), input: transport.NewQueue(capacity), jobs: newScheduler(ctx, p.Service, capacity)}
}

func (a *actor[M, Msg]) close() { a.jobs.close(); a.projections.scope.Dispose() }

func (a *actor[M, Msg]) transition(msg Msg, initial, replay bool) (err error) {
	defer func() {
		if fault := recover(); fault != nil {
			err = fmt.Errorf("revision %d: %v", a.revision+1, fault)
		}
	}()
	if initial && a.p.Project != nil {
		a.p.View = a.p.Project(a.projections)
	}
	next := Next[M, Msg, None](a.p.Initial).Issue(a.p.Init...)
	if !initial {
		next = a.p.Feature.Update(a.p.Clone(a.model), msg)
	}
	model := a.p.Clone(next.model)
	if err = a.jobs.validate(next.commands); err != nil {
		return err
	}
	var tree Tree
	if a.p.Scopes != nil {
		tree = a.p.Scopes(a.p.Clone(model))
	}
	for _, c := range next.commands {
		if !tree.Live(c.Owner) {
			return fmt.Errorf("command for retired instance")
		}
	}
	if len(next.commands) > 0 && a.p.Failure == nil {
		return fmt.Errorf("commands require a failure mapper")
	}
	if len(a.facts)+len(next.facts)+len(next.commands) > maxCommands {
		return fmt.Errorf("parent inbox full")
	}
	wanted := map[slot]Subscription{}
	if a.p.Subscriptions != nil {
		for _, source := range a.p.Subscriptions(a.p.Clone(model)) {
			k := slot{source.Owner, source.Key}
			if _, dup := wanted[k]; dup || k.key == "" || !tree.Live(k.owner) || a.p.Watch == nil {
				return fmt.Errorf("invalid subscription %q", source.Key)
			}
			wanted[k] = source
		}
	}
	if len(wanted) > maxSubscriptions {
		return fmt.Errorf("subscription capacity exceeded")
	}
	v := &View[Msg]{bindings: make(map[*ui.Node]ui.Binding), actions: make(map[string]Msg), identity: map[string]identity{}}
	defer a.projections.clear()
	commit := a.projections.stage(model)
	root := a.p.View(v, a.p.Clone(model))
	for node, b := range v.bindings {
		if b.Action == "" {
			continue
		}
		id := v.identity[b.Action]
		if !tree.Live(id.owner) {
			return fmt.Errorf("action on retired scope")
		}
		id.since = a.revision + 1
		if a.view != nil {
			if old, ok := a.view.identity[b.Action]; ok && old.owner == id.owner {
				id = old
			}
		}
		v.identity[b.Action] = id
		b.Target.Epoch = id.since
		v.bindings[node] = b
	}
	scene := ui.Scene{Revision: a.revision + 1, Width: a.p.Window.Width, Height: a.p.Window.Height, Root: ui.ExportTree(root, v.bindings), Focus: v.focus, FocusToken: v.token}
	if _, err = ui.MountScene(scene.Root, nil); err != nil {
		return err
	}
	if err = a.jobs.ctx.Err(); err != nil {
		return err
	}
	// The actor is the only writer. Serialization and all user callbacks must
	// succeed before either the model or a renderable revision can change.
	publish, err := a.mail.Stage(scene)
	if err != nil {
		return err
	}
	a.model, a.view, a.revision = model, v, scene.Revision
	commit()
	if err := publish(); err != nil {
		return err
	}
	a.tree = tree
	if !replay {
		a.jobs.reconcile(tree, wanted, a.p.Watch)
		a.facts = append(a.facts, next.facts...)
		for _, cmd := range next.commands {
			if rejected := a.jobs.issue(cmd); rejected != nil {
				a.facts = append(a.facts, fact[Msg]{cmd.Owner, a.p.Failure(*rejected, Rejected)})
			}
		}
		a.jobs.pump()
	}
	return nil
}

func (a *actor[M, Msg]) resolve(e transport.Event) (Msg, bool) {
	var zero Msg
	if e.Revision == 0 || e.Revision > a.revision {
		return zero, false
	}
	if e.Kind == "text" || e.Kind == "backspace" {
		if a.view.edit == nil || e.FocusToken != a.view.token || e.Target != a.view.focus {
			return zero, false
		}
		return a.view.edit(e.Text, e.Kind == "backspace"), true
	}
	id, exists := a.view.identity[e.Kind]
	if !exists || e.Revision < id.since || e.Target != (ui.KeyRef{Epoch: id.since}) {
		return zero, false
	}
	msg, ok := a.view.actions[e.Kind]
	return msg, ok
}

func (a *actor[M, Msg]) serve(ctx context.Context, started chan<- error, done chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(done)
	defer a.close()
	var zero Msg
	err := a.transition(zero, true, false)
	started <- err
	if err != nil {
		return
	}
	preferResult, servedFact := false, false
	for ctx.Err() == nil {
		if len(a.facts) > 0 && (!servedFact || len(a.input.Events())+len(a.jobs.done) == 0) {
			servedFact = true
			f := a.facts[0]
			a.facts = a.facts[1:]
			if a.tree.Live(f.target) {
				if err := a.transition(f.msg, false, false); err != nil && a.p.Fault != nil {
					a.p.Fault(err)
				}
			}
			continue
		}
		servedFact = false
		event, result, isResult, ok := receive(ctx, a.input.Events(), a.jobs.done, preferResult)
		if !ok || ctx.Err() != nil {
			return
		}
		preferResult = !isResult
		var msg Msg
		if isResult {
			msg, ok = a.jobs.accept(result)
			if ok && result.fault != nil {
				if a.p.Fault != nil {
					a.p.Fault(result.fault)
				}
				if result.subscription.key != "" {
					continue
				}
				msg = a.p.Failure(result.request, Unknown)
			}
		} else {
			msg, ok = a.resolve(event)
		}
		if !ok {
			continue
		}
		if err := a.transition(msg, false, false); err != nil {
			if a.p.Fault != nil {
				a.p.Fault(err)
			}
			if isResult && result.subscription.key == "" {
				if e := a.transition(a.p.Failure(result.request, Unknown), false, false); e != nil {
					a.fatal <- fmt.Errorf("terminal recovery failed: %w", e)
					return
				}
			}
		}
	}
}

// Run owns the native event pump and render clock until quit or cancellation.
func Run[M, Msg any](parent context.Context, p Program[M, Msg]) error {
	return run(parent, p, nil)
}

func run[M, Msg any](parent context.Context, p Program[M, Msg], test *playback) error {
	w, atlas, err := ui.OpenRenderer(p.Window.Title, p.Window.Width, p.Window.Height, p.Window.Renderer)
	if err != nil {
		return err
	}
	defer w.Close()
	defer atlas.Close()
	r := engine.NewRenderer(w, atlas)
	ctx, cancel := context.WithCancel(parent)
	a := newActor(ctx, p, 64)
	started, done := make(chan error, 1), make(chan struct{})
	go a.serve(ctx, started, done)
	defer func() { cancel(); <-done }()
	if err := <-started; err != nil {
		return err
	}
	start := time.Now()
	var pending transport.Event
	for ctx.Err() == nil {
		select {
		case err := <-a.fatal:
			return err
		default:
		}
		if pending.Kind != "" && a.input.Offer(pending) {
			pending = transport.Event{}
		}
		timeout := 8
		if r.Engine.Active() || r.Current.Revision == 0 {
			timeout = 0
		}
		if pending.Kind == "" {
			input := w.PollInput(timeout)
			if input.Kind == 1 {
				return nil
			}
			if e, ok := r.Displayed.Event(input); ok && !a.input.Offer(e) {
				pending = e
			}
		} else {
			time.Sleep(time.Millisecond)
		}
		active := r.Engine.Active()
		r.Advance(time.Since(start))
		scene, changed, err := a.mail.After(r.Current.Revision)
		if err != nil {
			return err
		}
		if changed {
			if err = r.Apply(scene); err != nil {
				return err
			}
		}
		if changed || active || w.NeedsRedraw() {
			before := time.Now()
			if _, err = r.Present(""); err != nil {
				return err
			}
			if test != nil {
				test.report.Render = append(test.report.Render, time.Since(before))
			}
		}
		if test != nil {
			done, err := test.advance(r, a.input)
			if done || err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}
