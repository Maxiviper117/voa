# Compute-native analytical glyph outlines

The probe complements, rather than replaces, Voa's hinted text atlas. A
glyph's original quadratic outline is retained in em space, not a scaled
bitmap or a distance-field texture. The shader evaluates analytical Bézier
intersections at the same 8×8 device sample centers used by ownraster.

Eric Lengyel's [2017 JCGT Slug paper](https://jcgt.org/published/0006/02/02/)
and [reference README](https://github.com/EricLengyel/Slug) inspired the
immutable curve and horizontal band cache. Our shaders are an original
sample-counting implementation, not the Slug antialiasing formula or copied
reference shader. This is not the commercial Slug library.

## Pipeline

- Prepare TrueType quadratic contours after shaping. Split at x and y
  extrema and preserve directed horizontal segments. Store conservative
  horizontal bands with entries sorted by decreasing maximum x. Upload
  curve, glyph, band and band-index SSBOs once per context. No glyph
  pixels or flattened device-space paths are uploaded.
- Each frame uploads glyph instances, full affine transforms and
  conservative screen tile membership. Rotation, reflection, scaling and
  shear happen in the shader. The measured default is `GlyphScanline`:
  each workgroup invocation solves one screen-space subrow's exact
  quadratic crossings, sorts up to 32, then accumulates complete sample
  intervals into shared row coverage. Rows with more than 32 crossings
  use direct em-space banded point tests rather than dropping coverage.
  `GlyphSharedScanline` additionally shares transformed curves within
  the workgroup, and `GlyphClassified` and `GlyphNaive` are local
  ray-based alternatives for physical-device profiling.
- Workgroup barriers protect shared coverage before each pixel paints
  the next glyph in original order. The result is an opaque ARGB R32UI
  device texture. A storage/image barrier and completion fence precede
  publication. Diagnostic pixel readback is separate. Context, programs,
  atlas, instance buffers and output texture are reusable.
- `Render` preserves the existing encoded source-over behavior;
  `RenderLinear` uses ownraster's shared Q16 decode/encode LUT for
  grayscale coverage compositing in linear light. The LUT is uploaded
  lazily once (263,168 bytes as uint entries); returning to encoded mode
  does not replace the atlas. Output remains opaque, not an LCD mask.

## Reproduction

Generate the test-only local font fixture (fontTools/Pillow are required
for the specimen and comparison, not the Go runtime):

```sh
result=/tmp/voa-glyph
mkdir -p "$result"
font=/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf
python3 tools/glyphgpu-fixture.py "$font" "$result/dejavu-sans.json"
export VOA_GLYPH_FIXTURE="$result/dejavu-sans.json"
export VOA_GLYPH_OUTPUT="$result"
VOA_GPU_REQUIRED=1 VOA_GLYPH_BENCH=1 LP_NUM_THREADS=2 GOMAXPROCS=2 \
  go test -count=1 -v ./internal/platform/gpuraster -run 'TestGlyph|TestFontGlyph'
python3 tools/glyphgpu-compare-hinted.py "$font" "$result"
bash model/verify-glyph-cache-lifetime.sh
```

Generated screenshots are actual GL texture readbacks; hinted comparison
uses local FreeType rendering through Pillow at the same pixel sizes and
requested hmtx advances. DejaVu's notice accompanies the test fixture.
The shipped code does not need this font, fontTools or Pillow.

## Verified results and limits

Only Mesa llvmpipe (software GL 4.5, LLVM 19.1.7) was available. The
selected kernel is based on the pinned 0–2 vCPU, LP_NUM_THREADS=2,
GOMAXPROCS=2 software fixture, **not a physical GPU ranking**:

- 320×180, 36 freshly transformed glyph instances, 10 timed warm frames:
  naive 26.53 ms median, classified 22.94 ms, unshared screen subrows
  8.68 ms, shared transformed curves 11.83 ms. Every variant produced
  identical pixels in all 12 frames including warm-up.
- Cache of 26 actual DejaVu Sans glyphs (479 curves, 312 bands, 1,426
  band references): 40,520 bytes once. Final animation instance/tile
  transfer: 13,404 bytes/frame, compared to 56,228 for the earlier
  fresh flattened-path GPU experiment (76.2% less transfer). The latter
  had a faster software rendering time on the small fixture; no claim
  of a real-device GPU speedup.
- Independent original-curve CPU bisection oracle matched every pixel
  of six mixed synthetic affine scenes and the 192×104 DejaVu Sans
  transformed sample. Compared with adaptive 1/16-pixel flattened CPU
  raster, 149/19,968 pixels differ, max channel 16, mean absolute
  channel difference 0.03158. The measured difference is curvature
  sampling, not reduced AA. Both encodings are tested; linear mode
  exactly matches the CPU Q16 glyph blend over three backgrounds.
- Complex crossing fallback, clipped/empty frames, invalid input and
  sample-center boundary regressions are covered. Bounded TLA-ts cache
  lifecycle model traversed 61 distinct states and detected all four
  intentionally broken cases: missing cache upload, missing linear LUT,
  publication without fence and cache mutation while leased.

The magnified specimen makes the limit explicit: unhinted vector contours
at 10–14 physical pixels have softer or uneven stems, especially in
uncompensated linear-light blending. Hinted FreeType stabilizes these
small stems, so preserve the hinted grayscale/LCD atlas for eligible
small UI text. The analytical path is promising for larger continuously
scaled/rotated text, not a universal replacement. This comparison is not
a claim that the hinted and unhinted shapes should be pixel-identical.

This headless path supports quadratic outlines only; font shaping,
fallback, hinting, variable selection and SDL presentation are separate.
It does not implement cubic CFF, color glyphs, text runs shaping or live
atlas growth. Desktop GL FP64 support is required. Coordinate precision
and driver behavior should be revalidated on physical NVIDIA/AMD/Intel
devices, and a Vulkan/D3D12/Metal SDL GPU implementation must preserve
the same coverage and blend oracle. No physical GPU or window presentation
has been tested.
