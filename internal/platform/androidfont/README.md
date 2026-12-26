# Native font-mask contract

`textmask` is shared by desktop Voa's production CPU atlas and Android:
exact ARGB-to-alpha transfer, dimension bounds, sparse masks and quarter-pixel
placement. Android's actual JNI provider supplies fallback-face glyph IDs,
device-pixel advances and visual positions, plus primary/secondary native
bidi caret stops. A face ID is local to one Java provider lifetime and never
reassigned while a Go cache can reference it. Face IDs distinguish font
instances, including their underlying font and variations; glyph number alone
is not a cache identity. The font size and x-phase are separate mask keys.

Wire format, little endian, exact lengths:

* Run: three float32 metrics (width, positive ascent, positive descent), uint32
  glyph count and caret count; glyph entries (face, glyph, float32 x/y); caret
  entries (UTF-16 offset, primary x, secondary x). The high bit of the face word marks a color-capable face; the remaining ID is in 1..4096. The decoder validates an
  offset at every Unicode scalar boundary and translates to UTF-8 bytes. A
  glyph is not a character. These are native caret positions, not a claim of
  grapheme navigation parity.
* Mask: uint32 width/height, signed int32 left/top offsets relative to baseline,
  then exactly width×height alpha bytes, or width×height premultiplied ARGB32 little-endian words when the high bit of the width word is set. Android bitmap row padding is stripped. Color payloads are capped at 8 Mi pixels, alpha at 32 Mi pixels. Zero-area masks have no coverage. Unsupported OS color font features remain device-dependent.

JNI local references are bounded to each call; raw JNIEnv and provider refs are
borrowed only during their originating Java callback. Cache misses fail closed,
do not poison caches, and retained ownraster display lists independently hold
immutable mask references through eviction. The fixture's real JNI implementation
is compiled against Android API 31+; host tests validate format, native glyph
identity/phase and exact retained coverage using controlled payloads, not the
Android OS text engine. The Android SceneFonts adapter now drives the actual shared CPUScene
with native font metrics, caret positions and phase-exact glyph masks.
The five bundled SVG outline icons use the portable Go coverage cache in
internal/icons; this requires neither an Android graphics call nor librsvg.
The bounded decoder supports the embedded 24×24 round-stroke paths (move,
line, horizontal/vertical, elliptical arc and close) and circles. It rejects
unknown icons, fills, transforms, unsupported path commands or styles instead
of substituting placeholders. Alpha-only masks are tinted and clipped by the
shared CPUScene, keyed by name and physical pixel size. Eviction does not
mutate retained mask references. Explicit font family/axis policy is below.
Device execution remains a separate acceptance gate.

TextShaper does not provide tab stops; tabs, line/paragraph breaks and NUL are
rejected rather than silently shaping against inconsistent layout metrics.

## Explicit family and variation requests

The shared style API (`style.Style.WithVariableFont`) now reaches Android
instead of failing every explicit request. The empty/default family retains
the existing bold/monospace behavior. On API 31+, `sans-serif`, `serif` and
`monospace` select Android's documented generic Typefaces. Generic names
are normalized; `monospace` also uses Voa's existing mono phase policy.
On API 34+, other installed system family names are admitted only when
`Typeface.getSystemFontFamilyName()` confirms the exact requested name.
An unverified alias or unknown family (including Android's silent default
fallback) is rejected; arbitrary named system families on API 31–33 remain
unsupported. Explicit app-owned families in the `app:` namespace are registered
from bounded Go-embedded bytes through the public Android package.

The Go request and run cache contain bounded UTF-8 family names and canonical
axis tags/values normalized to the Android float32 API. The JNI provider
constructs native FontVariationAxis settings on the same TextPaint used by
TextShaper and StaticLayout. Paint's success alone is insufficient: Android
can ignore undefined axes. Each actual native font face must report every
requested axis at the requested coordinate, and its public read-only
SFNT/TTC `fvar` table must define that coordinate within its valid range.
The entire run fails if any fallback cannot prove the explicit settings;
the provider does not silently replace the requested style with a default.
This is deliberately stricter than permissive CSS-style fallback.

Native identities include the actual Font, collection index, style and
effective axes. New IDs stay private until the complete run is accepted;
rejected runs cannot exhaust the native identity table. Retained mask
references remain immutable across Go cache eviction. The native probe
uses explicit generic families and reports whether a native variable
weight is actually accepted on a given device, never treating a rejected
probe as success. Android composition supports grayscale masks and individual native color glyphs. Optical-size parity and actual device execution remain separate acceptance gates.

Run `bash tools/android/test-font-requests.sh` for JVM-only validation of
request bounds, exact effective axes and synthetic SFNT/TTC axis-table
fixtures. The Go acceptance test exercises the actual shared CPUScene with
a controlled native-provider fixture, not an Android text rasterizer.

The provider returns a reserved one-byte axis-rejection status only when its
explicit native coordinate proof fails. Go checks that the request actually
contains axes before constructing a typed `style.FontAxisRejection`; all
other malformed/native errors remain fatal. No rejected run or substitute
is cached under a strict request. Controlled applications may explicitly map
this error to a model message through `Program.RecoverFont`; the host retires
input and mounts a fresh revision after that actor receipt. The font provider
never clears axes itself. See the Android example for the model-backed policy.


## Native color glyphs

The selected face's bounded SFNT/TTC table directory determines whether a
color glyph is possible (COLR, CBDT, sbix or SVG). Capability is not a claim
that every glyph in that face is colored. Candidate glyphs use an opaque
authored foreground and one native ARGB_8888 glyph bitmap; the native
foreground is part of that candidate's raster key, since some COLR layers
depend on it. Ordinary faces keep the same alpha mask keys and painter.
Native raw ABGR words (Android Bitmap.Config documentation) are converted
to little-endian premultiplied ARGB without unpremultiplication. The Go
decoder rejects malformed dimensions, format mismatch and non-premultiplied
channels. Voa's retained CPU compositor owns immutable color samples, clip,
source-over opacity once, fractional translation and affine sampling;
intrinsic pixels are never recolored or filtered through a grayscale mask.
No native UI painter or external rendering dependency is introduced.
The Android probe builds with SDK35/API31, but actual device emoji/font
coverage and native raster fidelity still require device acceptance.
