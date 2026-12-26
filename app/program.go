package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"time"

	"github.com/Maxiviper117/voa/internal/nativehost"
	engine "github.com/Maxiviper117/voa/internal/render"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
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
	Window   Window
	Controls func(*Controls[M, Msg]) *ui.FocusScope
	History  *History[M, Msg]
	Initial  M
	Clone    func(M) M
	Feature  Feature[M, Msg, None]
	View     func(*View[Msg], M) *ui.Node
	Template func(*Projections[M]) func(*View[Msg]) *ui.Node
	Project  func(*Projections[M]) func(*View[Msg], M) *ui.Node
	Service  Service[Msg]
	Init     []Command
	Fault    func(error)
	// RecoverFont optionally maps a rejected explicit Android axis request in a
	// controlled program to
	// an application message on the actor. Return false to keep strict failure.
	// A successful recovery must publish a valid new scene. Invoked once until
	// the recovered scene is actually presented.
	RecoverFont   func(style.FontAxisRejection) (Msg, bool)
	Failure       func(Request, Failure) Msg
	Scopes        func(M) Tree
	Subscriptions func(M) []Subscription
	Watch         Watch[Msg]
}

type actor[M, Msg any] struct {
	ctx            context.Context
	p              Program[M, Msg]
	controls       *Controls[M, Msg]
	template       func(*View[Msg]) *ui.Node
	scene          ui.Scene
	model          M
	revision       uint64
	nextDropID     uint64
	lastDropSerial uint64
	view           *View[Msg]
	mail           transport.Mailbox
	projections    *Projections[M]
	input          *transport.Queue
	jobs           *scheduler[Msg]
	tree           Tree
	facts          []fact[Msg]
	fatal          chan error
}

func newActor[M, Msg any](ctx context.Context, p Program[M, Msg], capacity int) *actor[M, Msg] {
	return &actor[M, Msg]{ctx: ctx, fatal: make(chan error, 1), p: p, projections: newProjections[M](), input: transport.NewQueue(capacity), jobs: newScheduler(ctx, p.Service, capacity)}
}

func (a *actor[M, Msg]) close() {
	if a.controls != nil {
		a.controls.Scope.Dispose()
	}
	a.jobs.close()
	a.projections.scope.Dispose()
}

func (a *actor[M, Msg]) admissionErr() error {
	if err := a.ctx.Err(); err != nil {
		return err
	}
	return a.jobs.ctx.Err()
}

func (a *actor[M, Msg]) transition(msg Msg, initial, replay bool) (err error) {
	if err = a.admissionErr(); err != nil {
		return err
	}
	if !initial && a.controls != nil {
		defer func() {
			if err != nil {
				a.controls.view(&View[Msg]{bindings: map[*ui.Node]ui.Binding{}}, a.p.Clone(a.model))
			}
		}()
	}
	defer func() {
		if fault := recover(); fault != nil {
			err = fmt.Errorf("revision %d: %v", a.revision+1, fault)
		}
	}()
	if initial && a.p.Controls != nil {
		rt := ui.NewRuntime()
		a.controls = &Controls[M, Msg]{Scope: rt.Scope(), rt: rt, initial: a.p.Clone(a.p.Initial)}
		a.controls.focus = a.p.Controls(a.controls)
		a.p.View = a.controls.view
	} else if initial && a.p.Template != nil {
		a.template = a.p.Template(a.projections)
	} else if initial && a.p.Project != nil {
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
	defer a.projections.clear()
	commit := a.projections.stage(model)
	v, scene := a.view, a.scene
	rebuild := initial || a.template == nil || a.projections.structural || !sameScopes(a.tree, tree)
	scene.Revision = a.revision + 1
	if rebuild {
		v = &View[Msg]{bindings: make(map[*ui.Node]ui.Binding), actions: make(map[string]Msg), identity: map[string]identity{}}
		var root *ui.Node
		if a.template != nil {
			root = a.template(v)
		} else {
			root = a.p.View(v, a.p.Clone(model))
		}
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
		if err = a.assignDropTargets(v, root, tree); err != nil {
			return err
		}
		scene = ui.Scene{Revision: a.revision + 1, Width: a.p.Window.Width, Height: a.p.Window.Height, Root: ui.ExportTree(root, v.bindings), Focus: v.focus, FocusToken: v.token}
		if _, err = ui.MountScene(scene.Root, nil); err != nil {
			return err
		}
	}
	root, patches := a.projections.patch(scene.Root, rebuild)
	scene.Root = root
	// The worker context is a child; parent Done may be closed before
	// cancellation has propagated to that child. Admission uses the
	// actor's own lifetime, not the scheduler's observation of it.
	if err = a.admissionErr(); err != nil {
		return err
	}
	// The actor is the only writer. Serialization and all user callbacks must
	// succeed before either the model or a renderable revision can change.
	publish, err := a.mail.Stage(scene)
	if err != nil {
		return err
	}
	// Serialization can outlive cancellation. Do not mutate committed
	// model/projections or publish if the actor was stopped while staging.
	if err = a.admissionErr(); err != nil {
		return err
	}
	before := a.model
	// A commit that leaves the full layout description and interaction
	// identity untouched cannot invalidate a hit on the displayed snapshot.
	// Advance the lower bound on every incompatible commit, including ABA.
	if c := a.controls; c != nil {
		if initial || !sameScopes(a.tree, tree) || !c.identity.Matches(c.focus) || !reflect.DeepEqual(a.scene.Root, scene.Root) {
			c.since = scene.Revision
			c.identity = c.focus.InputIdentity()
		}
	}
	a.scene = scene
	a.model, a.view, a.revision = model, v, scene.Revision
	commit()
	if err := publish(); err != nil {
		return err
	}
	a.tree = tree
	a.projections.patches += patches
	if !initial && a.p.History != nil {
		a.p.History.record(before, msg, Entry{a.revision, len(next.commands), a.projections.evaluations, a.projections.invalidations, a.projections.patches})
	}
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
	if e.Drop != nil {
		return a.resolveDrop(*e.Drop)
	}
	if e.Revision == 0 || e.Revision > a.revision {
		return zero, false
	}
	if msg, ok := a.view.navigation[e.Kind]; ok {
		return msg, e.FocusToken == a.view.token && e.Target == a.view.focus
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

// recoverFont is an application-owned model transition, never a renderer
// substitution or rollback of a previously committed input.
func (a *actor[M, Msg]) recoverFont(e transport.Event) (err error) {
	if e.FontRejection == nil || a.p.RecoverFont == nil || e.Revision == 0 || e.Revision > a.revision {
		return fmt.Errorf("invalid font recovery request")
	}
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("font recovery: %v", cause)
		}
	}()
	msg, ok := a.p.RecoverFont(*e.FontRejection)
	if !ok {
		return e.FontRejection
	}
	if a.controls != nil {
		a.controls.focus.Handle(ui.ControlInput{Kind: 8}) // clear drag, focus, IME preedit and clipboard
	}
	return a.transition(msg, false, false)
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
		if !isResult {
			var inputErr error
			if event.FontRejection != nil {
				inputErr = a.recoverFont(event)
			} else if event.Control != nil {
				inputErr = a.control(event, false)
			} else if resolved, valid := a.resolve(event); valid {
				inputErr = a.transition(resolved, false, false)
			} else {
				inputErr = fmt.Errorf("obsolete input %d", event.Seq)
			}
			if event.Control != nil && a.controls != nil {
				request := a.controls.focus.TakeClipboardRequest()
				if inputErr != nil {
					request = ui.ClipboardRequest{}
				}
				event.AcknowledgeControl(a.revision, inputErr, request)
			} else {
				event.Acknowledge(a.revision, inputErr)
			}
			if inputErr != nil && a.p.Fault != nil {
				a.p.Fault(inputErr)
			}
			continue
		}
		msg, ok := a.jobs.accept(result)
		if ok && result.fault != nil {
			if a.p.Fault != nil {
				a.p.Fault(result.fault)
			}
			if result.subscription.key != "" {
				continue
			}
			msg = a.p.Failure(result.request, Unknown)
		}
		if !ok {
			continue
		}
		if err := a.transition(msg, false, false); err != nil {
			if a.p.Fault != nil {
				a.p.Fault(err)
			}
			if result.subscription.key == "" {
				if e := a.transition(a.p.Failure(result.request, Unknown), false, false); e != nil {
					a.fatal <- fmt.Errorf("terminal recovery failed: %w", e)
					return
				}
			}
		}
	}
}

// RunHosted runs the actual application actor, ordered input and present
// receipt loop on a supplied native window and scene painter. The caller
// constructs them on the native owner thread; RunHosted owns their close
// sequence. Native-only launchers bind their lifecycle/input adapters here.
func RunHosted[M, Msg any](parent context.Context, p Program[M, Msg], w nativehost.Window, atlas nativehost.Painter) error {
	if w == nil || atlas == nil {
		return fmt.Errorf("missing native host or scene painter")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return runHostedLoop(parent, p, w, atlas, engine.NewHostedRenderer(w, atlas), nil, 64, nil)
}

// Optional desktop playback and native acceptance instrumentation share
// the production owner loop without being required by a mobile build.
type loopPlayback interface {
	active() bool
	recordRender(time.Duration)
	advance(*engine.Renderer, *transport.Queue, bool) (bool, error)
}
type frameProbe func(*engine.Renderer, bool, bool) error

func runHostedLoop[M, Msg any](parent context.Context, p Program[M, Msg], w nativehost.Window, atlas nativehost.Painter, r *engine.Renderer, test loopPlayback, capacity int, probe frameProbe) error {
	defer w.Close()
	defer atlas.Close()
	ctx, cancel := context.WithCancel(parent)
	a := newActor(ctx, p, capacity)
	wake := w.WakeNotifier()
	pulse := make(chan struct{}, 1)
	a.mail.SetNotifier(func() {
		select {
		case pulse <- struct{}{}:
		default:
		}
		wake.Notify()
	})
	// Wake native idle waits on context cancellation too. Join this
	// callback before the window's native resources are destroyed.
	wakeDone := make(chan struct{})
	stopWake := context.AfterFunc(ctx, func() { wake.Notify(); close(wakeDone) })
	defer func() {
		if !stopWake() {
			<-wakeDone
		}
	}()
	started, done := make(chan error, 1), make(chan struct{})
	go a.serve(ctx, started, done)
	defer func() { cancel(); <-done }()
	if err := <-started; err != nil {
		return err
	}
	start := time.Now()
	pace := engine.NewPacer(w.RefreshRate())
	const idleWait = 64 * time.Millisecond
	const gateWait = 2 * time.Millisecond
	nextRefresh := time.Duration(0)
	var pending transport.Event
	var awaitingDrop uint64
	var awaitingAccessibility uint64
	var awaiting <-chan transport.Delivery
	var barrier uint64
	var rejectedRevision uint64
	var recoveryAck <-chan transport.Delivery
	recovering := false
	recoverFrame := func(failed error, revision uint64) error {
		var rejection *style.FontAxisRejection
		retire, supported := w.(nativehost.PresentationRetirer)
		if recovering || p.Controls == nil || p.RecoverFont == nil || !supported || revision == 0 || !errors.As(failed, &rejection) || rejection == nil || rejection.Variations == "" {
			return failed
		}
		// The failed mount may already have mutated retained nodes. Retire both
		// native admission and render geometry; retain the actual posted pixels.
		retire.RetirePresentation()
		r.RetireFailedScene()
		pending = transport.Event{}
		awaiting = nil // its one-shot buffered receipt cannot reopen retired contexts
		awaitingAccessibility, awaitingDrop, barrier = 0, 0, 0
		rejectedRevision = revision
		recovering = true
		recoveryAck = a.input.OfferTracked(transport.Event{Revision: revision, FontRejection: rejection})
		if recoveryAck == nil {
			return fmt.Errorf("font recovery input unexpectedly full: %w", failed)
		}
		return nil
	}
	// Reuse the gate timer; normal input/idle waits are in the host, which a
	// publication wakes without a spin loop or direct OS calls from the actor.
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	renderDue := func() (bool, error) {
		if recoveryAck != nil {
			select {
			case ack := <-recoveryAck:
				recoveryAck = nil
				if ack.Err != nil {
					return false, ack.Err
				}
				if ack.Revision <= rejectedRevision {
					return false, fmt.Errorf("font recovery did not publish a new revision")
				}
				barrier = ack.Revision
			default:
				return false, nil
			}
		}
		if w.Suspended() {
			return false, nil
		}
		now := time.Since(start)
		active, _ := r.Engine.FrameDemand(now)
		work := a.mail.Pending(max(r.Current.Revision, rejectedRevision)) || active || w.NeedsRedraw()
		presented := false
		if work && pace.Wait(now, true, idleWait) == 0 {
			r.Advance(now)
			snap, changed, err := a.mail.After(max(r.Current.Revision, rejectedRevision))
			if err != nil {
				return false, err
			}
			if changed {
				// A native resize can arrive while the actor is blocked.
				// Never resize back to stale startup dimensions.
				if err := atlas.SyncDrawable(); err != nil {
					return false, err
				}
				snap.Width, snap.Height = w.Metrics().LogicalSize()
				if err := r.Apply(snap); err != nil {
					return false, recoverFrame(err, snap.Revision)
				}
			}
			presented = changed || active || w.NeedsRedraw()
			if presented {
				before := time.Now()
				st, err := r.Present("")
				if err != nil {
					return false, recoverFrame(err, r.Current.Revision)
				}
				if st.Deferred {
					pace.Deferred(time.Since(start))
					return false, nil
				}
				pace.Presented(now, time.Since(start))
				if !w.NeedsRedraw() {
					recovering = false
				}
				if test != nil {
					test.recordRender(time.Since(before))
				}
			}
		}
		return presented, nil
	}
	var liveErr error
	var livePresented bool
	stopLive := w.SetLiveFrame(func() {
		if liveErr != nil || ctx.Err() != nil {
			return
		}
		defer func() {
			if cause := recover(); cause != nil {
				liveErr = fmt.Errorf("live resize frame: %v", cause)
			}
		}()
		p, e := renderDue()
		livePresented = livePresented || p
		liveErr = e
	})
	defer stopLive()
	for ctx.Err() == nil {
		select {
		case err := <-a.fatal:
			return err
		default:
		}
		if !recovering && pending.Kind != "" && a.input.Offer(pending) {
			pending = transport.Event{}
		}
		if awaiting != nil {
			select {
			case ack := <-awaiting:
				barrier = ack.Revision
				if awaitingAccessibility != 0 {
					if sink, ok := w.(nativehost.AccessibilityWindow); ok {
						sink.CompleteAccessibility(awaitingAccessibility, ack.Revision)
					}
					awaitingAccessibility = 0
				}
				if awaitingDrop != 0 {
					w.CompleteDrop(awaitingDrop, ack.Err == nil)
					awaitingDrop = 0
				}
				if ack.Err == nil && ack.Clipboard.ID != 0 {
					w.RequestClipboard(ack.Clipboard)
				}
				awaiting = nil
			default:
			}
		}
		playing := test != nil && test.active()
		// Never remove an ordered native event until there is room to
		// accept it. Lifecycle processing and rendering continue even
		// while the actor is blocked or a control receipt is in flight.
		blocked := recoveryAck != nil || recovering || playing || pending.Kind != "" || awaiting != nil || barrier > r.Displayed.Revision || r.Displayed.Revision == 0 || w.NeedsRedraw()
		if blocked {
			quit, err := w.PumpLifecycle()
			if liveErr != nil {
				return liveErr
			}
			if err != nil || quit {
				return err
			}
		}
		now := time.Since(start)
		if now >= nextRefresh {
			pace.SetRefreshRate(w.RefreshRate())
			w.PollDisplayMetrics()
			blocked = blocked || w.NeedsRedraw()
			nextRefresh = now + time.Second
		}
		active, cueDelay := r.Engine.FrameDemand(now)
		work := recoveryAck == nil && !w.Suspended() && (a.mail.Pending(max(r.Current.Revision, rejectedRevision)) || active || w.NeedsRedraw())
		fallback := idleWait
		if cueDelay >= 0 && !active {
			fallback = min(fallback, cueDelay)
		}
		wait := pace.Wait(now, work, fallback)
		if blocked {
			// A platform wake may sit behind blocked native input. Use
			// the Go publication pulse and receipt here, with bounded
			// lifecycle polling for resize/close and queue space.
			wait = min(wait, gateWait)
			if wait > 0 {
				timer.Reset(wait)
				select {
				case <-ctx.Done():
				case <-pulse:
				case ack := <-awaiting:
					barrier = ack.Revision
					if awaitingAccessibility != 0 {
						if sink, ok := w.(nativehost.AccessibilityWindow); ok {
							sink.CompleteAccessibility(awaitingAccessibility, ack.Revision)
						}
						awaitingAccessibility = 0
					}
					if awaitingDrop != 0 {
						w.CompleteDrop(awaitingDrop, ack.Err == nil)
						awaitingDrop = 0
					}
					if ack.Err == nil && ack.Clipboard.ID != 0 {
						w.RequestClipboard(ack.Clipboard)
					}
					awaiting = nil
				case <-timer.C:
				}
				timer.Stop()
			}
		} else if p.Controls != nil {
			w.ResumeIMEInput()
			input := w.PollLatestControl(engine.PollMilliseconds(wait))
			if liveErr != nil {
				return liveErr
			}
			if input.Kind == 1 {
				return w.EventError()
			}
			if input.Kind > 1 && input.Kind != 3 {
				var event transport.Event
				if input.Drop != nil {
					event = transport.Event{Revision: input.Drop.Revision, Drop: input.Drop}
					awaitingDrop = input.Drop.Serial
				} else {
					event = controlEvent(r, input)
					if input.Kind == scene.AccessibilityClickKind {
						awaitingAccessibility = input.AccessibilitySerial
					}
				}
				if awaiting = a.input.OfferTracked(event); awaiting == nil {
					return fmt.Errorf("control input unexpectedly full")
				}
			}
		} else {
			raw := w.PollControl(engine.PollMilliseconds(wait))
			input := nativehost.NativeInput{Kind: raw.Kind, X: raw.X, Y: raw.Y, Key: raw.Key, Text: raw.Text}
			if raw.PointerType != 0 && !raw.Primary || raw.Kind > 5 {
				input.Kind = 3
			}
			if liveErr != nil {
				return liveErr
			}
			if input.Kind == 1 {
				return w.EventError()
			}
			if raw.Drop != nil {
				event := transport.Event{Revision: raw.Drop.Revision, Drop: raw.Drop}
				awaitingDrop = raw.Drop.Serial
				if awaiting = a.input.OfferTracked(event); awaiting == nil {
					return fmt.Errorf("drop input unexpectedly full")
				}
			} else if e, ok := r.Displayed.Event(input); ok && !a.input.Offer(e) {
				pending = e
			}
		}
		// Render independently of the blocked OS event pump. A modal expose
		// callback may already have presented a frame during the wait.
		if liveErr != nil {
			return liveErr
		}
		presented, err := renderDue()
		if err != nil {
			return err
		}
		presented = presented || livePresented
		livePresented = false
		if probe != nil {
			if err := probe(r, pending.Kind != "", presented); err != nil {
				return err
			}
		}
		if test != nil {
			if awaiting != nil || barrier > r.Displayed.Revision {
				continue
			}
			done, err := test.advance(r, a.input, p.Controls != nil)
			if done || err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}
