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
