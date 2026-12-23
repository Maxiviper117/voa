# Programs and features

The application actor serializes updates. Treat models, messages and typed
command inputs as immutable values. Clone maps and slices in Program.Clone.
A reducer returns app.Next with optional Issue and Emit calls. Services get
a context and a request after commit. Use app.WithInput and app.Input with
a distinct Go type for each operation. See the [Workspace reducer](../cmd/workspace/model.go)
and [store](../cmd/workspace/store.go).

Use a plain View for small pages. Project registers read-only selectors and
rebuilds the view on each transition. Template constructs the view from
selectors alone. All selectors are evaluated before commit. A change to any
structural selector or mount rebuilds the template, including action and focus
bindings. BindLabel applies text to a present keyed node, including on remount.
For label-only edits the actor copies the changed scene paths. Serialization
and renderer reconciliation still operate on a complete snapshot.

Use stable keys for the same semantic action. Change the key or feature mount
when replacing a target. Text events also require a matching focus session.
Use Tree.Mount, Route and Lift for children. Persist the returned tree across
updates. A committed child fact targets its original live parent.

The scheduler limits commands to eight executing and 64 waiting per actor.
Latest supersedes reads. SingleFlight rejects duplicates. Queue serializes
a key. Parallel adds a per-key limit. Canceled workers retain capacity until
they exit. A separate pool allows eight subscriptions. Handlers must honor
cancellation. Rejected means the worker never started. Unknown means a write
might have happened. Reconcile or retry with the same service operation ID.
Workspace uses a single local writer and stores the result and operation ledger
together. It does not coordinate multiple processes.

## Verification

NewStory runs deterministic transitions. Send terminal messages and child facts
explicitly. Scene returns a detached snapshot. Play drives native SDL input.
Set Program.History to a fresh History per run to retain 64 accepted messages
and their preceding models in memory. Entries exposes only revision and counts.
Replay reconstructs a separate inert story through a retained revision. Keep
payloads private and never put I/O in view, clone, subscription descriptions
or reducer callbacks.

Run the following with native Go dependencies and npm tla 0.0.24 on PATH.

```sh
go test -race ./app ./cmd/workspace ./demo/pages
go test ./cmd/workspace -bench Title -benchmem -benchtime 100x
bash model/verify-program.sh
```

Program.tla starts with one save, one queued successor, one completion slot
and continuously available native input. Finish models the worker send,
Input and Accept model receive arbitration, and Commit models terminal handling
before the next launch. Weak fairness assumes a returning worker, a scheduled
actor and a terminating handler. TestActorCapacityOne exercises the analogous
Go path. Mutants allow starvation, premature launch and dispatch after disposal.

Projection.tla bounds revisions to 0–3. Every update changes text and the
second changes actions and focus. Present can skip revisions. Mutants leave
actions or focus stale or display an older revision. TestTemplateInvalidatesStructureWithLabel
covers the combined change. The script checks both process status and the
specific property failure. The models abstract away real rendering, storage,
worker counts and native scheduling. They do not prove the Go implementation.

## Task comparison on Windows amd64

Set VOA_TASK_NATIVE=1, then run the following with the combined native SDK.

```sh
go test -p 1 -tags=sdl3gpu,blend2d ./demo/fixtures ./cmd/tasks -run 'Latency|Editing' -bench Edit -benchtime 100x -v -count=1
```

One serial i5-12600K run used Blend2D at 1160 by 820, the same layout, 1,200
records, 10 visible rows, and 50 insert/backspace pairs on row 3 after focus.

| Metric | Signal fixture | Typed Tasks |
| --- | ---: | ---: |
| Live Go heap delta after initial scene and GC | 3,114,416 B | 183,088 B |
| Edit through scene publication | 193 us | 158 us |
| Allocations per edit | 253 | 20 |
| Allocated bytes per edit | 149,702 | 124,992 |
| Draw p50 / p95 | 2.00 / 3.00 ms | 2.00 / 3.00 ms |
| Inject to presented revision p50 / p95 | 10.00 / 11.50 ms | 9.50 / 11.00 ms |

Both changed 100 labels. Tasks evaluated two selectors per edit and patched
one node each time. Mid-string caret changes rebuild the visible template.
The signal fixture mounts all row scopes. Tasks keeps records and mounts
only visible editors. Heap deltas exclude native allocations and history.
Timings include the 8 ms input poll. The signal fixture handles input inline
before polling. The program actor can overlap polling and uses history during
playback. Draw excludes scene application. These are indicative samples,
not hardware input or compositor timings. The Go benchmarks exclude rendering
and history. Use the Tasks report and Unified commands only for renderer tests.

## Controlled inputs and shutdown

Use Program.Controls to mount a focus scope once. BindControl turns each
validated primitive write into a typed message. Use Controls.Send for
buttons. A visual-only event delivers the zero message, so the reducer
must preserve its model in that case. Each tracked input has its own buffered receipt. Play waits for the actor to
acknowledge that input and for presentation to reach the acknowledged revision.
An inert control can finish at its starting revision. WaitFor still inspects
the displayed tree. An unrelated commit alone cannot complete a step.

The renderer transfers a detached
copy of presented bounds. Acknowledgment gates the next control event
until the actor has processed the previous one and the frame is visible.
The actor owns focus, control state, drag sessions and modal traversal.

Normal subscription return ends that descriptor. A panic on a current
generation also reaches Program.Fault. Remove and re-add the subscription,
change its descriptor or remount its owner to restart it. Late terminals
cannot unregister the replacement.

A displayed control event remains compatible across contiguous commits with
the same scene description, mount ancestry and active control identities.
The actor compares the control instances, their revisions, focus, overlay
and drag capture before applying geometry. It rejects a changed scene
conservatively, even if only an unrelated visible label changed. Reverting
a change cannot revive an older event. Controls still validate activation
using the ordinary focus and behavior dispatch paths.

Admission.tla models one displayed input and up to two intervening commits,
including a disabled target and a change back to its original appearance.
Weak fairness assumes dispatch, presentation and playback can run. Run
`bash model/verify-program.sh` to check compatibility, one-shot delivery,
exact acknowledgment and progress against five injected defects. See
TestControlCompatibility, TestNativeCompletionBeforeClick,
TestPlaybackRequiresExactReceipt and TestNativeDisabledReceipt.

On native input saturation one extra pending event is retained and later
events stay in SDL. The render thread continues to pump OS lifecycle events.
Quit requests shutdown immediately and retires undelivered work. Teardown
still waits for a running reducer or service to return. With native backends
enabled, TestRunLoopUnderBackpressure exercises the production loop at
capacity one, including real text, quit, resize, expose and animation.
