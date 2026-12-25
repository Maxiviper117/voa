# Native text-input contract

A platform owner receives `IMEFocus` only after the corresponding frame is
presented. Session identifies a mounted focus lifetime; generation retires
old editor state on unexpected model/selection edits or rejection. Revision
advances for each accepted editor transaction within that generation, including
composing-only and selection-only requests. Native input batches carry increasing
serials and explicit-range requests also echo the presented revision. An old
generation or old revision cannot change current text or mark.

Native text is UTF-8 across the FIFO. Native UTF-16 APIs must first normalize
through `IMEPreeditFromUTF16`, `UTF16ExplicitRange`,
`UTF16ExplicitSelection` or the deletion/caret helpers. Reject a half surrogate,
out-of-window range or malformed text, rather than rounding. The selection
direction is retained. No surrounding context is exposed without opt-in.

* `Replace` is an exact ordered byte range in the **before** context. It
  requires a commit (possibly explicitly empty) and cannot be combined with
  surrounding-delete lengths.
* `Mark` and `Selection` are ranges in the deterministic **after** context
  (after commit/delete and implicit caret, but before applying explicit
  selection). An explicit selection and relative commit caret are mutually
  exclusive. The actor resolves both against that same candidate, never a
  shifted context window. All ranges must validate before any model write.
* A mark without composing text underlines existing text and preserves the
  committed selection. An empty mark-only range clears composition. A mark
  with composing text visually replaces its independent range without
  modifying the committed label. A selection-only transaction retains the
  existing anchored composition unless a new mark or preedit is supplied.
* A later commit without `Replace` uses the current anchored range, not the
  latent selection; a commit with `Replace` uses the explicitly supplied
  replacement. No implicit union or expansion. A legacy surrounding-delete
  commit over an anchored range is ambiguous and is rejected.
* All model mutations pass through the normal controlled value and
  before-action path. The immutable candidate is applied at most once; the
  actor checks the exact model and selection receipt. Rejection or unexpected
  transformation retires the context and discards the composing projection.
  Marking alone never calls the model.

Example Android normalization: for `A😀BC` with UTF-16 cursor 5, convert
setComposingRegion(1, 3) into the explicit mark [1, 5) in UTF-8. The cursor
remains 5 in UTF-16. Then commit `é` with Android cursor argument 1, using the
new revision, producing `AéBC` with UTF-16 cursor 2. Never use the old cursor as
the replacement range. This example is covered by portable tests; a native
Android connection will still need synchronous shadow state and batch/receipt
reconciliation. Cocoa's native range origins must be normalized by its own
adapter before using this contract. Existing XIM, IMM and Wayland protocols
remain supported through the original non-range paths.


## Synchronous native queries and receipt

The presented focus also carries the last accepted native serial, an
explicit cropped-window indicator and UTF-16 origin/length, and a detached
composing projection only with full opt-in context. The native owner must
not infer full content from a cropped or private editor.

An explicit empty composing replacement is distinct from marking existing
text or finishing composition. Its projected text omits the reserved region
until commit. A visual selection can be in the entire projected document,
including outside the mark, while the editor's latent selection remains
separate. Both are validated before applying the candidate. See
[the shared synchronous native owner](../platform/imeowner/README.md) for
nested batch, query and receipt semantics.
