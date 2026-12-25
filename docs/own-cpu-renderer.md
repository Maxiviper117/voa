# Voa's native CPU renderer

`ui.CPU` and the software fallback of `ui.Auto` select the Voa-owned
retained CPU canvas, with native Win32/XCB window integration by default. SDL2 and SDL3 are explicit legacy comparison adapters. Blend2D
is now an explicit comparison backend rather than a production requirement.
The ordinary app/program interface, events, focus, modal/input ordering,
scene revisions, renderer-thread ownership and DPI lifecycle are unchanged.

## Renderer contract

- **Shapes:** Voa integrates exact axis-aligned rounded rectangle coverage and
  samples rotated horizontal intervals in device space. The same algorithm
  covers fills, strokes, transparent rings, focus rings, fractional
  coordinates, radii and animated transforms. See [shape coverage](shape-coverage.md).
- **Text and icons:** the existing HarfBuzz/Pango/FreeType glyph service and SVG
  mask service provide immutable grayscale coverage. Voa owns the mask cache,
  color composition, clipping, affine sampling and the framebuffer. Glyph
  masks use color-correct linear-light composition; icons use ordinary
  source-over. The CPU mask cache is capped at 4,096 entries or 24 MiB of
  allocated masks and acceleration spans. A live glyph/icon mask may outlive
  its cache entry because prepared and prior display lists own its pointer.
  There is no fixed-size GPU texture atlas exhaustion on the CPU backend.
- **Damage:** equal painter-ordered commands are compared exactly in 64-pixel
  tiles, including mask identity, geometry, color and opacity. Adjacent changed tiles are coalesced into non-overlapping rectangles and
  replayed from the current plan, with clipping; when most
  pixels are damaged, one full repaint is cheaper. No hash collision or
  previously presented SDL backbuffer can produce stale pixels.
- **Motion:** integer device translations and opacity may reuse prepared
  coverage. Fractional translations, scale and rotation re-integrate shape
  coverage in device coordinates; glyph/icon masks are sampled in the
  transformed quadrilateral, including partial crop edges. Fractional 1:1
  translation uses a bounded 8 MiB cache of area-filtered grayscale masks
  at 1/256 pixel precision; static draw lists are compiled once. Static and moving
  layer ordering is retained. Expose, resize, DPI and GPU-loss fallback
  rebuild the software framebuffer and font generation safely.
- **Transport:** SDL owns the native window, event queue, a presentation
  texture and the final copy/present. Only dirty regions of the already
  composited opaque ARGB surface are uploaded. No CPU shape, text or image
  is submitted to SDL's triangle rasterizer or to Blend2D. The renderer
  selects the best available compiled SIMD span routines, with a scalar
  fallback.

Hardware SDL3 GPU rendering remains selectable and uses the shared quality
shape preparation. The standalone GPU compute/vector glyph research and
opt-in LCD/stem-darkening research are not yet the default hardware or text
paths; the default CPU uses safe grayscale linear-light text. Font shaping
and SVG glyph/mask generation deliberately continue to use the existing
native font/icon services, not an off-the-shelf whole-scene painter.

## Reproduce

```sh
# SDL2 or SDL3; no Blend2D required for ordinary CPU rendering.
SDL_VIDEODRIVER=dummy go run -tags legacysdl ./cmd/kitchen -capture artifacts/kitchen-own
SDL_VIDEODRIVER=dummy go run -tags legacysdl ./cmd/behaviorlab -capture artifacts/behavior-own
SDL_VIDEODRIVER=dummy go run -tags legacysdl ./cmd/saas -capture artifacts/saas-own
SDL_VIDEODRIVER=dummy go run -tags legacysdl ./cmd/motionlab -renderer cpu -capture artifacts/motion-own -no-frame-capture
SDL_VIDEODRIVER=dummy go run -tags legacysdl ./cmd/unified -renderer cpu -capture artifacts/unified-own
VOA_ACTOR_NATIVE=cpu SDL_VIDEODRIVER=dummy go test -tags legacysdl ./app -run '^TestNativeDragBurst$' -v
VOA_SHAPE_BACKEND=own SDL_VIDEODRIVER=dummy go test -tags legacysdl ./internal/platform -run '^Test(ProductionOwnCPU|NativeRoundedShapeMorph|NativeShapeMotionCoverage)' -v
go test ./internal/ownraster -run '^Test(RetainedCanvas|RoundedCoverage)'
```

The retained-canvas tests compare incremental redraws with fresh full
replays byte-for-byte, verify clipped and transformed masks, and assert
that unchanged frames and small changes do not repaint the entire
framebuffer. Native regressions exercise real SVG icons, text edits,
eviction with prepared references, motion, resize and fallback. Use the
existing explicit `-blend2d -tiled`, `-software`, and `-legacy-native`
fixture flags to compare other renderers.

## Current measurements

Linux cloud, SDL2 dummy/software presentation, 1160×780 Motion Lab,
472 frames and no PNG encoding during the timed benchmark: Voa CPU
1.85ms median / 5.97ms p95; zero GPU glyph atlas uploads, no full repaints
during the motion frames, and 71,368,704 presentation bytes total.
These are host-specific observations, not physical Windows/GPU guarantees.
Unified passed four consecutive 1,000-row runs (35/37/39/38 animation
frames during a 580 ms app stall, zero glyph uploads, correct queued input
and resize).
The #23 native 120-event slider reversal test passed three times with five
presentations and the correct final value of 5%; median queue-drain time
was about 81ms. This is not a measurement of physical mouse latency.
