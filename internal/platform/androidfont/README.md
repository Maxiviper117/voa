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
  entries (UTF-16 offset, primary x, secondary x). The decoder validates an
  offset at every Unicode scalar boundary and translates to UTF-8 bytes. A
  glyph is not a character. These are native caret positions, not a claim of
  grapheme navigation parity.
* Mask: uint32 width/height, signed int32 left/top offsets relative to baseline,
  then exactly width×height alpha bytes. Android bitmap row padding is stripped.
  Zero-area masks have no coverage. Unsupported color layers are grayscale.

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
mutate retained mask references. Custom font family/axes still fail explicitly.
Device execution remains a separate acceptance gate.

TextShaper does not provide tab stops; tabs, line/paragraph breaks and NUL are
rejected rather than silently shaping against inconsistent layout metrics.
