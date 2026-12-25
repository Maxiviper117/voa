# Native input-method composition

An input method may deliver composition text, a committed edit, and a request
to delete surrounding text in one transaction. The editor remains the owner
of committed application state. Composition is a temporary visual projection
and never becomes a model value, undo operation, or selection notification.
The same projected text is shaped for CPU and GPU, including a preedit
underline, selected composition range and visible or hidden insertion caret.
The candidate anchor uses the projected caret, even when the visual caret
is hidden.

Native adapters emit `IMEUpdateKind` with the presented editor generation,
an increasing serial, and a single immutable batch. Retired generations,
duplicate serials, malformed Unicode, invalid byte boundaries, unsafe
surrounding deletions and reducer rejection cannot edit a different editor.
A rejected batch retires the composition context and clears its projection.

Surrounding text is private by default. An editor can explicitly opt in with
`ControlOptions.AllowIMESurrounding`; the native snapshot contains at most
4,000 UTF-8 bytes of committed text and aligned cursor/anchor offsets. It
never contains preedit text. A platform adapter must not request deletion
outside this offered window. Sensitive fields should never enable it.

The [native Wayland text-input-v3 adapter](native-wayland.md#native-wayland-text-input)
maps protocol commit/done serials to editor generations and publishes each
native batch only at its done boundary. Native XIM and Win32 committed-text
events remain compatible.

## Verification

```sh
go test ./behavior ./ui ./app ./internal/scene ./internal/render -run 'TestAtomicIME|TestIME'
bash model/verify-ime-composition.sh
python tools/acceptance/run.py IMEComposition
python tools/acceptance/run.py IMEComposition --negative-control
```

## Portable native ranges and post-commit selection

Cocoa NSTextInputClient and Android InputConnection express ranges in UTF-16
code units. Voa's editor continues to own UTF-8 committed text and rune
selection. The portable text index contract translates exact scalar boundaries,
validates surrogate pairs, and converts an opted-in bounded surrounding
snapshot to native cursor/anchor, deletion (UTF-16 or scalar units), and
replacement ranges which cover the latent selection. Disjoint replacement
requests are rejected rather than guessed; an explicit range transaction is
a separate requirement for the complete native adapters.

An explicit empty commit can replace a selection: it is not confused with
the absence of a commit. A native relative post-commit caret request is
calculated against the complete resulting value in the actor, without
disclosing that value to a private editor's input method. Out-of-document
positions clamp safely; a half-surrogate position invalidates the entire
transaction. Native FIFO records preserve the commit-presence flag and
caret offset, and invalid records retire the composing context.

The pure contract and existing desktop FIFO bridges are exercised in
Linux tests. This does not implement Cocoa NSTextInputClient or Android
InputConnection yet; those require native lifecycle and composing-range
adapters, real host testing and on-device IME acceptance.

```sh
go test ./internal/textdoc ./internal/scene ./behavior ./ui -run 'TestUTF16|TestPortableIME'
bash model/verify-portable-ime.sh
python tools/acceptance/run.py PortableIME
python tools/acceptance/run.py PortableIME --negative-control
```

Platform API references: [Apple NSTextInputClient](https://developer.apple.com/documentation/appkit/nstextinputclient)
and [Android InputConnection](https://developer.android.com/reference/android/view/inputmethod/InputConnection).
