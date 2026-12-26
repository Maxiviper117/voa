# Synchronous native input owner

The owner is the shared, OS-thread-serialized state machine for native
range-based text input APIs (Android InputConnection and Cocoa NSTextInputClient).
It is not a native OS host, nor a separate model or renderer.

1. After a real successful frame, the renderer sends the detached
   `scene.IMEFocus` (session, generation, revision, accepted serial,
   opted-in bounded context, composing projection and caret rectangle).
   Call `Present` and restart native input after Opened/Reset/Closed as
   appropriate. On native focus loss, immediately present an empty focus.
2. Synchronous native queries read `Query`, `TextBeforeCursor`,
   `TextAfterCursor`, `TextRange` or `SelectedText`: the full explicitly
   offered projected text, including local composing changes. Query ranges
   are UTF-16. Never fabricate a document for private/cropped context.
   `Context` exposes only the offered bounded window and its UTF-16 origin.
3. A nested native batch opens with `BeginBatch`. Mutators update only an
   immutable local candidate. Compose, mark, finish, selection, deletion and
   commit semantics keep the marked range distinct from selection. The
   ephemeral empty replacement can hide reserved old text without committing
   it; directional selection outside/inside composing text is independently
   projected. Partial re-marking preserves still-composing overlap and
   materializes only text that ceased to be composing.
4. After the outer `EndBatch`, `TakeUpdate` converts the resulting committed
   candidate to an exact scalar-boundary replacement and post-edit
   mark/selection, with a separate visual selection. Ordinary (non-batched)
   calls use the same path. A single ordered batch enters native FIFO; no
   subsequent batch can be emitted before its exact receipt.
5. Native callbacks can continue updating the synchronous local shadow while
   the actor is busy. `MarkDispatched(generation, serial)` marks an event only when dequeued for
   actor delivery. The renderer publishes the *actual* presented actor receipt.
   Acknowledged requires exact generation/revision/serial and complete
   candidate text, selection and composing projection; queued subsequent edits
   remain local until the preceding receipt matches. Stale frames are ignored.
   A mismatch discards unconfirmed work and requires native restart.
6. At the existing app control receipt + frame barrier (`ResumeIMEInput`),
   call `ResumeAfterBarrier(generation, serial)` with the exact dequeued event. A still-unacknowledged **dispatched** batch
   means no exact receipt came back; reset local speculative state and never
   replay. Calling it before dequeue does not reject an event.

Private editors do not offer a native query document. `QueuePrivate` admits
one simple non-range commit or preedit, with exact serial/revision receipt
but no disclosed value. Cropped public windows also accept blind commits
and unanchored preedit, with exact same-disclosure-mode receipts; a change
to a full context restarts the native owner. Absolute edit transactions
require a full offered document. Invalid UTF-16
scalar boundaries, oversized changes and operations outside a known range
fail atomically; complete-context surrounding deletion clamps to available
characters and excludes the selection/composing union. Bounded queries return
only valid complete UTF-16 scalar boundaries.

The native Android bridge is integrated with SDK31+ InputConnection;
actual device and Cocoa integration/desktop acceptance remain outstanding. They must run their synchronous callbacks on a
serialized native owner lane, preserve lifecycle generation, deliver the
outermost batch, and honor the tracked app and frame barrier. This package
contains no OS API calls and never accesses application model signals.
