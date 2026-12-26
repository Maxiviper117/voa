# Voa repository instructions

## Applications

- Build ordinary apps with `app.Program` and `app.Run`. Keep the window, actor, native input and scene publication inside `app/`. Use Studio for a minimal example and Workspace for nested features.
- Keep business state in immutable models. Return a new `app.Step` from pure typed updates. Clone reference fields and never mutate shared message values. Restrict signals to committed projections and local visual behavior.
- Use `app.BindControl` for model-backed control values and `Controls.Send` for validated actions. Keep hover, focus and drag local. Use `app.Select` for template structure, actions and focus. Use `app.BindLabel` only for display text. Test simultaneous structural and text changes. Keep selectors and views deterministic.
- Keep IME preedit in the native input-method UI; correlate complete results with the presented editor generation and actor receipt. Never route both native results and their synthesized character messages. Recheck focus, model, selection and native input-context lifetimes. For explicit native ranges, bind every transaction to the offered IME revision as well as generation and serial. Keep the composing range independent of selection; validate the entire candidate and successor ranges before committing. Native range-based callbacks use the shared owner in internal/platform/imeowner: local query shadow, one dispatched batch, exact presented generation/revision/serial/candidate receipt, and reset without replay after the actor/frame barrier.
- Declare external file/text drop zones with `View.DropTargetAt` or `Controls.DropTarget`. Keep paths inert until an explicitly authorized application effect; do not retrieve external data on hover. Preserve presented target generations and copy-only native admission.
- Route child output to its owning parent. Scope commands and subscriptions to live mounts. Use typed command inputs, handle rejection and unknown outcomes, and keep durable operation IDs distinct from requests. Never publish model changes from a worker.
- Exercise reducers with `app.NewStory`, native paths with `app.Play`, and dispatcher or projection changes with `bash model/verify-program.sh`.

## Components and behavior

- Start with the pure Go controllers in `behavior/`. Reuse or extend them before adding a primitive. Keep transitions deterministic given state and explicit inputs, including elapsed time. Run effects and I/O in adapters. Never duplicate interaction logic across primitives.
- Use `ui/` for declarative constructors, typed options and composition. Give each primitive its own `<name>.go` and colocated `<name>_test.go`. Preserve public APIs and compatibility adapters unless the user explicitly approves a breaking change.
- Route mouse, keyboard, accessibility and agent actions through the same validated transition. For activation, use the shared `Control` path through `behavior.Dispatch`. Preserve source metadata, disabled and visibility checks, cancellation and agent policy. Never bypass validation by writing signals directly from input adapters. Native accessibility uses immutable accepted semantic projections, stable actor IDs, clipped physical geometry and exact revision-bound activation through the actor. Validate semantic action compatibility and finite range values at both host and actor; use the same controlled slider value path and never synthesize pointer positions for range actions. Canonicalize mixed as distinct from checked; use a single controlled TriStateCheckbox value for atomic mixed transitions, and reject redundant semantic selection of an already selected radio. Expose only a select trigger’s visible selected value, never editor text; retire background semantic controls while a popup owns input, and retire option IDs after dismissal. Retire native virtual IDs on surface/focus loss; never expose input/editor values through the bounded supported-role adapter or route accessibility focus into keyboard focus.
- Use `signal/` for local visual state, derived values, effects and batching. Register cleanup with the owning scope. Keep `ui/` scope and text bindings thin.
- Use `style/` for Tailwind-like utilities, theme tokens, named slots, overrides and unstyled variants. Use `motion/` for reusable springs, transitions and timing. Keep animation loops out of primitives.
- Prefer concrete types and composition. Introduce small interfaces at real boundaries. Avoid deep package hierarchies and speculative generic frameworks.

## Engine dependencies and ownership

Keep every `internal/` package independent of `ui/`, including transitive imports. Public adapters may depend on the engine.

- `internal/scene` owns renderer-neutral nodes, snapshots, identities and revisions. It uses `internal/layout` for measurement and arrangement. Keep layout independent of the renderer and platform.
- `internal/runtime` transports scene snapshots and ordered input. Treat published snapshots as immutable. Preserve mailbox serialization, increasing revisions and the event queue’s single producer.
- `internal/render` coordinates presentation using scene, runtime, motion and platform. Keep application state on the app thread and presentation on the render thread. Reserve `unified/` for renderer and transport fixtures. Never expose fixture state as an app API.
- Untagged Go builds are SDL-free CPU builds; `nativevulkan` enables native GPU selection, and `legacysdl` or `sdl3gpu` explicitly opt into legacy adapters. `nativeonly` remains a compatibility alias. Native host fixtures use a memory-backed presenter only by explicit construction; never silently fall back to a fixture when real window creation fails. Audit actual executable imports and packaged DLLs, not merely startup resource counters.
- Native Vulkan uses independently polled acquire, submit and present fences. Never recycle a slot or swapchain from graphics-fence completion alone, and never publish hit geometry on a deferred frame. Compile the `nativevulkan` tag; exercise actual headless GPU readback and the typed scene test when the Vulkan ICD supports it (see `internal/platform/vulkan/README.md`).
- Keep app.Program and the receipt/presentation barrier platform-neutral. Implement `internal/nativehost.Window` and `Painter` for each native host, and use the same `app.RunHosted` actor loop. Native CPU surface adapters must report the admitted epoch and actual transferred damage; deferred or stale posts cannot publish input geometry.
- Keep production vertices, rounded coverage, focus/border/background and editor paint commands in `internal/rendergeo`. Native upload adapters borrow pointer-free records only with compile-time ABI size/alignment/offset checks; do not introduce a second platform-specific UI painter. Reuse CPUFrame for retained mask ownership, static/moving display lists and quad decoding; CPUScene prepares real scene.Node geometry from native font providers and portable icon masks.
- Isolate SDL, cgo, OS-specific integration and native handle lifetimes in `internal/platform` on the locked OS thread. Share CPU damage/invalidation through `internal/platform/cpupresent` and logical metrics through `internal/platform/display`. Android surface destruction must retire the exact epoch and drain all prior native drawing leases before returning; do not report an old post as current. Keep the existing `internal/threadid` helper limited to diagnostics. Store SVGs and notices in `internal/icons/assets`. Only the SVGs are embedded. The portable outline icon decoder admits only supported embedded SVG features, uses ownraster, and fails explicitly on unsupported assets. Keep alpha-only icon cache entries separate from glyph typography and immutable across eviction. Android font requests carry canonical bounded family/axes at float32 precision; verify exact named system families with the supported API and every effective requested axis against the actual face and its read-only fvar table. Reject unsupported or unverified settings; stage new face IDs until the whole native run validates. Never substitute a guessed family or painter.

- Android application packaging: register one fresh typed `app.Program` factory using `android.Register` from main.init, not main.main. Keep the shared Android JNI bridge in `android/` and Java assets under `tools/android`; external apps must not copy JNI or import internal packages. Run `bash tools/android/test-external-app.sh <output-directory>` with the SDK/NDK configured for changes to the packager, adapter or manifest; use `bash tools/android/test-font-requests.sh` for font-request JVM validation. Preserve independent session lifetime, exact native receipt and distinct APK identity. Every output writer acquires the shared canonical directory lock before modifying artifacts; never unlink a live lock, publish only verified APKs and retain the prior APK and signing key on failure. Debug cross-build is not device execution.

## Go formatting and linting

- Keep Go code clean as you write it. Use idiomatic names, consistent method receivers and meaningful Go doc comments that begin with the exported identifier.
- After every Go change, including new files and tests, run `gofmt -w <files>` only on the files you changed. Verify `gofmt -l <files>` prints nothing.
- Run `golint ./...` before finishing. If `golint` is missing, use `go run golang.org/x/lint/golint@v0.0.0-20241112194109-818c5a804067 ./...`. Check the output even when the command exits successfully.
- Aim for zero warnings. Fix all findings introduced by your changes and rerun both checks. Preserve public APIs and avoid suppressing warnings. Report any remaining findings or checks you could not run.

## Verification

- Add colocated unit and regression tests for changed behavior, including equivalent actions across input sources. Model important state-machine and concurrency invariants in `model/` with TLA-ts. With `tla` on PATH, run the matching scripts, such as `bash model/verify-controls.sh` or `bash model/verify-scene.sh`.
- Follow [README.md](README.md) for native dependencies and capture commands. Run `go test ./...`, `go test -race ./...`, `go vet ./...` and `go build ./cmd/...`. Preserve Windows and Linux CI.
- Exercise `kitchen` for controls, `behaviorlab` for interactions and `unified` for rendering, stale input and thread ownership. Run the fixtures relevant to the change and report any checks you could not verify.

### AgNesse acceptance tests

- Use AgNesse alongside Go tests and TLA-ts for observable native behavior. Keep it test-only. Run only trusted pages and fixtures because they can launch commands.
- For border or renderer changes, follow the [Windows setup](tools/acceptance/README.md) for Java 21, Python 3, Blend2D and SDL3 hardware GPU support. From the repository root in the configured desktop shell, run both commands.

```powershell
python tools/acceptance/run.py Borders
python tools/acceptance/run.py Borders --negative-control
```

- Expect 24 correct answers normally. The Borders negative control must reject only the deliberately tightened 100% CPU corner threshold, with 23 correct answers. Report exceptions, missing backends or unexpected results. Inspect captures and `results.json` in the printed directory under `artifacts/agnesse/`.
- For a new page, follow [Borders.md](demo/pages/Specs/Borders.md). Place the Markdown decision table in the Go fixture's `Specs/` directory. Measure fresh native output in Go, expose it through a thin adapter in `tools/acceptance/voa_fixture.py`, and register the package, test, output variable and expected answer count in `PAGES` in `tools/acceptance/run.py`. Give each negative control its own expected failure.

## Commit signing

Always use the GitHub CLI (`gh`) to create GitHub-signed commits. Follow the `gh-sign-commit` skill when available. Review the staged diff and target branch first. GitHub signing publishes directly to the remote branch, so confirm publication is authorized. Verify the signature and branch head afterward. If signing fails, preserve staged changes and report the blocker. Never fall back to local signing or unsigned commits.

## Pull requests

Always open pull requests as drafts. Leave them in draft until the user explicitly asks to mark them ready for review.

## Git worktrees

Never create or use Git worktrees. Always work in the existing local checkout. Do not use worktrees for isolation, parallel tasks, reviews, or pull requests. If the requested work cannot safely be done in the current checkout, stop and explain the issue.

- Android app font families: public `android.RegisterFontFamily` owns bounded copied embedded bytes in the `app:` namespace and freezes at initial native session creation. JNI copies the bounded registry; the native provider builds every family in a temporary map with public Font/FontFamily/CustomFallbackBuilder APIs and publishes only on complete success. Do not read arbitrary font files, silently alias missing families, or bypass per-face explicit axis proof. Run the bundled-font Go, JVM, TLA-ts and AgNesse contracts plus actual external APK audit. Distinguish strict font errors terminating the hosted loop from recoverable editing.

- Strict Android variation recovery is explicit and actor-driven through `Program.RecoverFont` on controlled programs. Only the reserved typed native axis rejection (not malformed payloads, unknown families, or arbitrary render errors) can trigger it. Retire native input/IME/clipboard/semantics and discard the failed retained tree before dispatching a recovery message. Preserve previously committed model values; never silently substitute axes. Require a fresh actor revision and real current-epoch post; a second failure before accepted presentation is terminal. Test resize/exposure during recovery, stale virtual IDs and tokens, exactly-once committed edits and uncommitted preedit retirement with TLA-ts, AgNesse, SDK builds and full regressions.

- Android native color glyphs: actual selected face capability comes from bounded SFNT/TTC tables. Use opaque authored foreground for color-capable glyph raster keys; keep ordinary alpha keys unchanged. Preserve native premultiplied ARGB through immutable ownraster glyphs, apply opacity once, never tint intrinsic RGB. Validate format/crop/size/channel bounds and cache ownership; use AndroidColorGlyph AgNesse, color model negative controls and actual dual-ABI APK audit. Do not claim OS emoji output from host fixtures.
