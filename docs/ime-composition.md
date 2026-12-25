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

This foundation does not yet bind Wayland text-input-v3; native XIM and
Win32 committed-text events remain compatible. The next adapter will map
protocol commit/done serials to editor generations and publish each native
batch only at its done boundary.

## Verification

```sh
go test ./behavior ./ui ./app ./internal/scene ./internal/render -run 'TestAtomicIME|TestIME'
bash model/verify-ime-composition.sh
python tools/acceptance/run.py IMEComposition
python tools/acceptance/run.py IMEComposition --negative-control
```
