# Android CPU surface NativeActivity acceptance canary

This is a **device probe**, not a finished Voa Android app. It uses the
production `androidsurface.Owner` and `Presenter`, actual Android
`NativeActivity` surface callbacks and the existing Voa ownraster painter
for a colored, rounded geometry/stride canary. It paints a full frame and
then requests a tiny partial damage transfer; Android may require a larger
area because of buffer rotation. Android's redraw and destroy callbacks
honor frame completion and the lease drain barrier. Rendering runs in a
separate locked Go OS thread.

On a Linux build host with a genuine Android NDK and `flock` (util-linux) installed:

```sh
export ANDROID_NDK_HOME=/path/to/android-ndk
bash tools/android/build-surface-probe.sh
```

This cross-links actual arm64-v8a and x86_64 API-26 shared libraries,
auditing NativeActivity/ANativeWindow symbols, native shared library
dependencies and 16 KiB ELF LOAD alignment (no SDL). Set
`ANDROID_NDK_TOOLCHAIN` if using an extracted official compiler/sysroot
with a different directory layout.

Optionally set `ANDROID_JAR` (API 35), `AAPT2`, `ZIPALIGN` and
`APKSIGNER_JAR` to installed Android build tooling. The script then
packages a pure NativeActivity APK (no Java source/Dex), stores native
libraries uncompressed with 16 KiB ZIP alignment, creates a throwaway local
debug keystore if needed, signs the debug probe and verifies signature,
alignment, package name and both ABIs. Do not use this debug key for any
production purpose. Generated output belongs in the ignored artifacts
directory (or an explicit scratch output directory).

When a device or emulator is authorized and available:

```sh
adb install -r artifacts/android-surface-probe/voa-surface-probe.apk
adb shell am start -n org.voa.surfaceprobe/android.app.NativeActivity
adb logcat -s VoaSurfaceProbe
```

Inspect the red/green/blue rounded surfaces, yellow patch and bottom stripe.
On rotation or surface re-creation, check new epoch / full damage, then
partial/expanded transfer pixels in logcat. Background and restore; verify
no stale-post errors or native crashes. This is a gate for physical/emulated
Android acceptance; a cross-compiled APK is not evidence of device execution.

Toolchain provenance for the verified cloud compile: public AOSP NDK r30
30.0.16248370 (commit
[92537cd408ece74f1a3d0fe608932c14221e796e](https://android.googlesource.com/toolchain/prebuilts/ndk/r30/+/92537cd408ece74f1a3d0fe608932c14221e796e),
official Android Clang 21.0.0 and sysroot). Public AOSP platform SDK prebuilts
commit [3af7c93524be6f51e092b87b17f009f13ee98b43](https://android.googlesource.com/platform/prebuilts/sdk/+/3af7c93524be6f51e092b87b17f009f13ee98b43),
API 35 android.jar, aapt2/zipalign/apksigner. Tool binaries are not vendored
in Voa. The normal platform build can use installed NDK/SDK under their
applicable terms.

Host-only pixel conversion:
```sh
bash tools/android/test-pixels.sh
```

## Native Android typography probe (API 31+)

`build-font-probe.sh` builds a separate debug-signed, dual-ABI SurfaceView
canary. In addition to the NDK and SDK requirements above, set `D8_JAR` to
the SDK build-tools D8/R8 JAR and use a JDK with the compiler module.
The Java worker uses Android TextShaper/PositionedGlyphs with fallback fonts,
StaticLayout's primary and secondary caret offsets, and allocates ALPHA_8
coverage for individual glyphs through Canvas.drawGlyphs. JNI sends bounded
UTF-16 text and tightly packed glyph masks; the shared Voa CPUScene measures and arranges actual scene.Node layout,
compiles shapes and glyph quads through the production CPUFrame, and posts
the native framebuffer using the ANativeWindow adapter. No SDL, web view, or Java application UI painter.

```sh
bash tools/android/build-font-probe.sh artifacts/android-font-probe
adb install -r artifacts/android-font-probe/voa-font-probe.apk
adb shell am start -n io.voa.fontprobe/.ProbeActivity
adb logcat -s VoaFontProbe
```

Device acceptance: verify a readable Latin, Arabic/Hebrew, Japanese/Indic and
supplementary-character specimen, rounded card, button and visual preedit.
Check the three log entries: initial full frame; fractional card motion;
identical idle scene with zero transferred pixels. Rotate or resize repeatedly
and ensure the worker drains on surface destruction. Inspect actual native
pixels before declaring visual parity. Monochrome glyph masks do not preserve
color emoji; exact family/axis support is described below. The five
embedded SVG outline icons are supported by the same pure Go coverage cache
as the interactive app; no general SVG parser is exposed. This
is an arranged retained Voa scene, not yet an interactive app.Program runtime
or proof of device execution. API 31 is required for TextShaper and
Canvas.drawGlyphs; exact font availability depends on device.

## Interactive native app.Program probe

The Activity runs the actual portable Voa app.Program loop, shared retained CPU
scene/painter and Android glyph provider. SurfaceHolder owns surface epochs and
redraw tickets; the Go worker owns posting, and stale native posts cannot
acknowledge a replacement drawable. Primary MotionEvent contacts feed the
ordered control mailbox in logical units only after a matching presentation.

```sh
bash tools/android/build-app-probe.sh artifacts/android-app-probe
adb install -r artifacts/android-app-probe/voa-app-probe.apk
adb shell am start -n io.voa.appprobe/.AppActivity
adb logcat -s VoaAppProbe
```

Device acceptance: toggle the switch, drag the volume slider, and tap Reset
(the default volume is 40 and the switch returns to enabled). Rotate while dragging,
background/resume, and repeatedly replace the surface; verify no stale release
activates a control, no blank redraw, and no worker uses a destroyed surface.
The controlled host and app acceptance tests run without an Android device;
cross-linking a signed APK does not establish device execution. Android InputConnection now uses the shared native IME owner for the explicitly
opted-in single-line Name editor. Tap the editor, type and compose supplementary
Unicode and CJK characters, change selection, delete around the cursor, and
close the keyboard. Same-SurfaceHolder resize preserves the native connection
so showing the keyboard does not cause a hide/show loop. Rapidly switch focus, rotate while composing, and verify
there are no stale replays. The Java UI only receives a native shadow snapshot,
and sends token-bound UTF-16 edits; only the actual Go app actor can commit the
document. Copy, cut, paste and select-all are supported through IME context-menu actions
and hardware Ctrl+A/C/X/V. The actor issues an explicit clipboard request; the
Android UI Handler returns its correlated OS result, and a cut only edits after
the write succeeds. Paste accepts actual text only, not URI coercion. Verify
failed/late writes cannot alter another editor. Extracted-text monitoring, native drop and color glyphs remain unsupported.
The header lightning icon uses the real bundled SVG via the native Go renderer,
not a Java bitmap or placeholder; inspect it at multiple display densities.

The interactive app probe admits Android hardware KeyEvent down callbacks via
the shared actor FIFO. Tab/Shift-Tab, arrows, enter, backspace/delete, home/end,
escape, control shortcuts, layout-translated Unicode scalars and repeated
key-downs reach the same Voa controls as desktop. Space is resolved against
presented actor focus at delivery; it either activates a control or inserts
text, never both. IME-synthesized keys must match their InputConnection at
admission and cannot cross the editor generation at dequeue. Native text
delivered with commitText is not reinjected as a key. Android combining-accent markers are intercepted by the native keyboard
bridge for focused editors. The UI-lane JNI callback invokes Android
KeyCharacterMap.getDeadChar; combined scalar or noncombinable two-scalar
fallback enters the actor FIFO as one text event. Pending accents are
bound to a device, surface and editor session (IME-synthetic keys also
bound to their native connection). Navigation, focus replacement, touch,
clipboard, native IME edits, and surface lifecycle retire the accent. No
marker is inserted as a scalar and no synthesized character duplicates an
IME commit. Non-keyboard controller events and physical device validation
remain separate.

The native IME opens for private and cropped editors too. Such connections
return null for document queries, leave EditorInfo selection unknown and set
NO_PERSONALIZED_LEARNING; they never send surrounding text or updateSelection.
A limited editor can accept native-supplied composing text, finish composing
and blind commits at the actor's actual selection. Batches are bounded and
serialized by exact receipts. Absolute ranges and relative cursor placement other than after insertion
are unavailable because the document is not disclosed. The actor accepts
standalone relative surrounding deletion in UTF-16 units or Unicode scalars,
clamps it to the committed document and preserves the selected/composing span.
A split surrogate rejects the entire operation and retires its connection.
It never returns document offsets or bytes to Android. During an open limited
batch, a deletion cannot be combined with another deletion or commit/compose:
the subsequent unsupported call returns false without altering the earlier
accepted draft. Full-document connections retain the normal mixed-batch API. Physical or synthesized backspace keys use the
ordinary actor key path. A change in disclosure mode or failed receipt
retires the connection and drops unacknowledged work without replay.

### Native accessibility (switch, button, slider, checkbox, radio and select)

The SurfaceView implements an Android AccessibilityNodeProvider, not native
widgets over the rendered Voa canvas. The actor projects active switch, button, slider, checkbox, radio and select/option names,
checked/disabled state, an explicit mixed checkbox state, and the slider’s integer 0–100 progress, the renderer clips physical coordinates against
the presented frame, and the host supplies stable virtual IDs for the current
surface/focus lifetime. Android exposes Switch, Button, SeekBar, CheckBox, RadioButton, Spinner and CheckedTextView semantics,
virtual focus/hover, text lookup, click, set-progress and incremental range actions. A mixed checkbox is checkable but not checked, with an explicit state description (“Mixed” in the current English probe); a selected radio is checked and does not offer a redundant click. A select projects its visibly displayed selected value separately from its label (1024 UTF-8 bytes per field, at most 128 nodes). Opening the popup replaces the semantic tree with the active options and Cancel. Selected options remain clickable because selecting the current value must dismiss the popup. Hidden background and retired option IDs cannot perform actions; the native tree clears retired accessibility focus while Voa restores the previous keyboard focus.
Set-progress rejects nonfinite or out-of-range values and rounds to the nearest
integer; scroll increments use the same five-point step as keyboard input. Screen-reader focus does
not move the real keyboard editor or disclose either editor's content.
Actions are ordered with touch/key/IME/clipboard, admitted only against the
current epoch, virtual ID and exact revision. The dequeue is the native
delivery boundary; actions still queued when a surface or focus retires are
discarded. Already delivered actions use normal actor revision and identity
validation. One in-flight semantic action waits for the actor receipt and its presented
revision before another action is admitted. No Java-side optimistic checked
or slider state. The actor invokes the existing controlled value, choice or button
transition through behavior.Dispatch with SourceAccessibility.

Device gate: use Android UiAutomation separately from TalkBack. Discover the
Native switch as a checkable virtual node, Volume as SeekBar with RangeInfo,
and Reset settings as a Button. Inspect clipped bounds at both densities/orientations.
Activate the switch, set range to 88, increment/decrement, then reset to 40. Discover Select all as a mixed CheckBox, activate to checked and then unchecked; choose Compact and Standard as mutually exclusive radio nodes;
observe actor-confirmed semantic state and pixels. Separately test TalkBack
spoken names, values, navigation and focus. Open Quality, choose High, reopen and choose High again, then cancel another opening; verify option selection, updated presented value, retired option identity, expected modal-only tree, and keyboard/editor focus restoration. Native TalkBack focus navigation across popup transitions is still a device gate.
Verify focus is independent of the Name editor and that the private Note is
absent from this limited virtual tree. Resize, background or replace the
surface while an action is pending and confirm no queued stale click replays.
The current adapter exposes seven supported roles (not full native accessibility,
editor accessibility or arbitrary semantic roles).
Controlled host/actor assertions and APK compilation do not prove TalkBack
or emulator/device execution.

## Package your own Go application (Android API 31+)

The reusable Android adapter now runs a Go application supplied by its own
module, not only Voa's internal probe. Use a Linux build host with `flock` (util-linux), the SDK/NDK,
JDK and tools above. From your own Go main package (with Voa as a dependency):

```go
func init() {
    if err := android.Register(program); err != nil {
        panic(err)
    }
}
func main() {} // the shared library starts through Android, not main()
```

`program` returns a fresh `app.Program[Model, Message]` on every Activity
creation. Import `github.com/Maxiviper117/voa/android` and build the ordinary
typed model, message and UI using `app` and `ui`. See
[the complete independent counter](example/main.go). For native controls use
`app.Controls`, which retains the shared behavior, IME and accessibility paths.

```sh
go run github.com/Maxiviper117/voa/cmd/voa-android \
  -id com.example.counter -label "My Counter" -out ./dist/android
```

This resolves the same Voa module version selected by your app (including
a local replace), compiles the shipped Java Activity and JNI bridge, links
your own Go main package for ARM64 and x86-64 and produces
`dist/android/voa-app.apk`. The custom application ID, version and label
are in the APK manifest; the fully qualified Activity class is a shared
implementation detail. Keep the output directory's debug signing key for
rebuilds; use a different output directory for a different application.
All Android packaging entry points take a nonblocking lock on the canonical
output directory before modifying build artifacts. A concurrent build is
rejected clearly; never remove the persistent `.voa-build.lock` file while
a builder may be running. A failed build keeps the prior published APK, not
a successful new build: check the command exit status before using the output.
The debug key is private and should not be distributed with the APK.
No external app imports Voa internal packages or copies JNI source.

This is a **debug APK** with Voa's own CPU rendering and no SDL/WebView;
release signing, AAB/Play publishing, custom app icons, Android lifecycle
persistence, GPU acceleration and full mobile accessibility remain separate
work. Additional native shared-library packaging is not supported yet.
The clean-module test is
`bash tools/android/test-external-app.sh /absolute/path/to/output`: it
builds the independent counter and original probe, checks their distinct
manifest identities, identical Android adapter dex, different Go program
libraries, SDK/ABI/imports, 16 KiB alignment and debug signatures. It does
not assert installation or execution on a phone; that still needs real
emulator/device acceptance.

### Device smoke (when an emulator or device is available)

Install the two verified debug APKs side by side, then launch these exact
components (the counter manifest does not use its application ID as the
Activity class namespace):

```sh
adb install /path/to/output/counter/voa-app.apk
adb install /path/to/output/probe/voa-app-probe.apk
adb shell am start -n com.example.independentcounter/io.voa.appprobe.AppActivity
adb shell am start -n io.voa.appprobe/io.voa.appprobe.AppActivity
```

Verify the actual independent first frames and an increment action on the
counter. For an update, rebuild the same application ID in the same output
directory and compare certificate digests with `apksigner verify --print-certs`
before `adb install -r`. A different debug certificate is a signing mismatch,
not a renderer failure. The counter is intentionally in-memory, not a
persistence test.

### App-owned font families (Android)

Supply licensed OpenType/TrueType bytes from your own Go application. No
platform asset paths or manual JNI code are needed.

```go
import _ "embed"

//go:embed fonts/brand.ttf
var brand []byte

func init() {
    if err := android.RegisterFontFamily("app:brand", android.FontFace{Data: brand}); err != nil {
        panic(err)
    }
    if err := android.Register(program); err != nil {
        panic(err)
    }
}

// In the view:
title := ui.Text("Welcome", "text-xl font-bold")
title.Style.FontFamily = "app:brand"
```

The same registration can include multiple faces (intrinsic style, explicit
TTCIndex for collections). Names are reserved `app:[a-z0-9_-]+` (64 bytes
maximum); limit 16 families, eight faces per family, 8 MiB per face and 16 MiB
total. Inputs are copied and frozen before the first native Activity. Native
Font.Builder and FontFamily.Builder validate actual faces and reject duplicate
intrinsic styles; all families must build before the session starts. Uncovered
characters use Android's sans-serif system fallback. Explicit axes still
require exact effective coordinate and fvar proof on *every* selected face;
unknown app-family names fail rather than silently substituting a system font.

The external counter example embeds a small original geometric variable-font
fixture (generated by `fonts/generate.py`, not intended as a general font).
It deliberately covers only limited Latin. APK audit checks the exact embedded
font bytes in each ABI and confirms they are absent from the original probe.
The fixture font is distributed under the repository MIT license.

Device acceptance: compare the fixture label to a system-font label. Verify a
native generic/editor run with `ação 日本語 العربية 😀` renders installed
fallback scripts and valid caret positions; emoji currently has monochrome
coverage only. Check an explicit wght=550 fixture run with Latin, then the
same mixed text. Unsupported fallback axes must reject with a diagnostic and
no partial native face admission. A controlled real actor/presenter test
currently confirms a strict font failure after a model update terminates
RunHosted, retires the surface and leaves the last admitted pixels unchanged;
it remains terminal unless the application explicitly opts into the
recovery hook below. Generic or unvaried bundled families are also appropriate
for unrestricted text entry.
No real Android OS shaping or device interaction is implied by the cross-build.

### Recover from an explicit axis rejection without changing the user's text

Strict font requests still fail closed; no renderer silently substitutes a
family or coordinate. Controlled programs may opt into **app-driven recovery**
using `Program.RecoverFont`. The callback runs on the actor and receives a
typed `style.FontAxisRejection` containing only family and canonical axes, not
editor text. Return a typed message to correct the application's style or
return false to retain the strict terminal error. For example:

```go
RecoverFont: func(e style.FontAxisRejection) (Message, bool) {
    if e.Family != "app:brand" || e.Variations != "wght=550" {
        return Message{}, false
    }
    return ClearBrandAxes, true
},
```

The reducer can clear the explicit axes and show a warning. Bind the root
typography with `ui.ControlOptions{Font: fontSignal}`, a model projection of
`style.FontSelection{Family: "app:brand", Variations: "wght=550"}`. The projection
is reapplied after conditional control slot styles, including focus changes.
The independent counter example now includes both a system-font editor and
bundled variable-font editor, and a visible message when its reducer clears
the rejected axes.

A previously committed edit remains committed. The rejected frame is not
presented. Voa retires stale hit regions, IME, clipboard, pointer and semantic
contexts, cancels the actor's preedit/focus, and mounts a new revision after
the recovery receipt. The last good pixels are retained until a real post
on the current drawable; expose or resize cannot manufacture a receipt.
Refocus the editor to continue typing. A second failure before an admitted
frame terminates rather than retries indefinitely. Unknown native errors,
malformed wire payloads, missing families, and requests without an explicit
recovery callback are not recoverable through this hook.

Controlled-host tests commit a mixed-script edit once, pause the recovery
message, retire native input, request a redraw and resize, reject the old
ticket and actions, then require a real fresh post before resuming editing.
A separate uncommitted mixed-script preedit is retired without committing
it. The generic editor, strict/declined/ineffective recovery and unclassified
native failure are tested. Physical Android IME, actual variable font
coverage and rendered fallback still require device acceptance.
