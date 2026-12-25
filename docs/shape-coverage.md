# Native rounded shape coverage

The normal atlas renderer draws rectangle fills, rounded fills, borders and
focus rings using device-pixel area coverage. This path is shared by native
Voa’s retained CPU canvas, SDL2/SDL3 geometry and the optional Blend2D compositor; it is not an alternate
widget or an application-level style setting. Glyphs and SVG masks use the existing raster services; the production CPU
canvas retains and composites masks directly without a GPU atlas.

## Why

The previous mesh approximated rounded fills with a 0.25-pixel chord tolerance,
and borders with a 0.05-pixel tolerance. The number of segments changed as a
radius animated. Vertex-fringe antialiasing also produced different coverage
on different rasterizers. A fractional 36-pixel circle-to-square diagnostic
made the problem particularly obvious on SDL's software renderer: asymmetric
filled contours, changing perceived stroke weights and non-monotonic fill
area as the radius decreased.

## Implementation

- Shared, sparse pixel coverage is emitted as disjoint, pixel-aligned
  rectangles. An axis-aligned rectangle uses analytic overlap, with the
  four curved quadrants integrated via the circle-sector antiderivative.
  A fully aligned opaque rectangle remains a single quad. There is no
  radius cutoff or variable polygon tessellation at the circle-to-square
  endpoint.
- A border computes outer and inset coverage independently. A translucent
  ring has coverage `outer - inner`. An opaque interior combines disjoint
  stroke and fill weights before source-over. This avoids drawing two
  overlapping translucent edges or hiding the background through a seam.
- Sparse adjacent runs are coalesced; the renderer caches paint-independent
  coverage using physical dimensions, corner radius, border width, pixel
  phase and clipping. The cache is bounded to 512 entries / 65,536 rectangles.
  Blend2D retains the group of rectangles as one shape command, and directly
  fills pixel-aligned runs, including constant-alpha edge pixels.
- Motion may reuse covered geometry for integer translation and opacity when
  the original geometry is not clipped. For fractional translation, scale,
  rotation and shapes moving into view, integrate the transformed rounded
  rectangle in device coordinates before drawing. Rotated geometry uses the
  union of two transformed rectangles and four disks with 32 vertical
  subpixel interval samples. This preserves motion quality at the cost of
  rebuilding those affected shape runs; it is not a physical GPU performance
  claim. Text and icons use the retained mask transforms.

## Repeatable checks

```sh
go test ./internal/ownraster -run '^TestRoundedCoverage'
SDL_VIDEODRIVER=dummy SDL_RENDER_DRIVER=software VOA_SHAPE_BACKEND=own \
  go test ./internal/platform -run '^TestNative(RoundedShapeMorph|ShapeMotionCoverage)$' -v
SDL_VIDEODRIVER=offscreen SDL_RENDER_DRIVER=opengl VOA_SHAPE_BACKEND=gl \
  go test -tags legacysdl ./internal/platform -run '^TestNative(RoundedShapeMorph|ShapeMotionCoverage)$' -v
```

Set `VOA_SHAPE_CAPTURE_DIR` to preserve the full 181-state morph captures.
The native test covers four physical geometry scales (100%, 125%, 150%,
200%), 1-pixel borders, transparent and filled interiors, fractional and
clipped movement, scale, rotation and opacity. The own-raster tests use an
independent two-dimensional supersampling oracle and verify monotonic filled
area and nonoverlapping coverage runs. The native pixel oracle verifies
standard source-over within a small rounding tolerance.

For the optional backend builds:

```sh
# With SDL3 installed and the existing build environment configured:
SDL_VIDEODRIVER=dummy go test -tags=sdl3gpu ./internal/platform \
  -run '^TestNative(RoundedShapeMorph|ShapeMotionCoverage)$'
# With SDL3 and Blend2D installed:
SDL_VIDEODRIVER=dummy VOA_SHAPE_BACKEND=blend2d \
  go test -tags=sdl3gpu,blend2d ./internal/platform \
  -run '^TestNative(RoundedShapeMorph|ShapeMotionCoverage)$'
# On real supported GPU hardware:
VOA_SHAPE_BACKEND=gpu go test -tags=sdl3gpu ./internal/platform \
  -run '^TestNative(RoundedShapeMorph|ShapeMotionCoverage)$'
```

`VOA_SHAPE_BENCH=1 go test ./internal/platform -run '^$' -bench
BenchmarkNativeRoundedShapeScene -benchmem` compares the previous mesh and
new coverage against the same native layouts, colors and frame presentation.
Use the same driver, host and test configuration for both numbers.

### Observed Linux software-rendered morph

Mean absolute pixel edge-coverage error (36px fractional placement, 61
identical radius steps, independent ideal 64×64 subpixel reference):

| Backend | Fill before | Fill after | 1px ring before | 1px ring after |
| --- | ---: | ---: | ---: | ---: |
| SDL2 software | 21.445% | 0.098% | 22.618% | 0.112% |
| SDL2 OpenGL / Mesa llvmpipe | 2.185% | 0.055% | 0.784% | 0.079% |

The previous SDL2 software path lost as much as 7.151 square pixels of filled
area between consecutive steps even though the radius decreased. The new
path did not lose fill area. These measurements are coverage-quality
diagnostics, not timings or hardware GPU benchmarks.

The quality tests are format-neutral and operate on actual captured pixels,
but physical Windows monitor DPI and hardware GPU presentation must still
be validated on the appropriate desktop. Arbitrary SVG/path rendering
remains a separate subsystem.
