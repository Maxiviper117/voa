# Pixman retained-motion experiment

This is an **experimental Linux-only retained-motion prototype**, not a complete Voa backend or a replacement recommendation. It starts from `827de9c9ec29bbfe568bdeda32b80948658e64e2`, the head of `demo/atomic-composition` when the experiment began, and is independent of the SDL3 software/Blend2D branch. The default build does not link Pixman.

## What is implemented

Build with `-tags pixman` and Pixman development headers (`pixman-1` pkg-config). `AtlasRenderer.MotionFrame` uses the existing scene, layout, retained geometry, layer poses, glyph shaping and icon masks. Go submits each existing shape/text batch once to C, where Pixman rasterizes triangles, transforms atlas alpha masks, composites premultiplied colors into a CPU buffer and then uploads that buffer to SDL for presentation. SDL still owns windowing, presentation and input. The ordinary `AtlasRenderer.Frame` and legacy Cairo paths still use their existing renderer. The Pixman tag is supported only on Linux with SDL2.

The prototype redraws and uploads the whole 1160×780 buffer (3,619,200 bytes) on every motion frame. It also still uploads new glyph/icon masks to the existing SDL atlas for the other path and copies their alpha to the Pixman atlas. There is no dirty-region implementation or measurement. Per-batch C calls avoid per-primitive cgo crossings, but each Pixman color run allocates and rasterizes triangle masks. Adjacent same-color triangles are batched to eliminate severe diagonal seams observed in an earlier per-triangle version. In separate exploratory runs this changed full-frame median from 15.05 ms to 9.85 ms; these were not controlled repetitions and are not a general optimization claim.

Limitations that prevent production use:

- Rounded meshes omit triangles with interpolated per-vertex fringe alpha, producing different edge coverage. Same-color translucent overlapping triangles can be grouped into one mask and therefore do not always preserve repeated-over blending.
- Translated and axis-aligned scaled atlas quads work; rotated atlas quads return an error. Solid geometry can rotate. Atlas clipping and filtering differ from SDL at edges. General image primitives are not implemented.
- Shapes/text follow the current retained path's static and moving layer order, but this prototype does not claim general scene paint-order equivalence outside that path. It does not supply dirty regions, Windows support or a Pixman implementation of the non-motion `Frame` path.

[Pixman upstream](https://www.pixman.org/) describes an MIT-licensed C software pixel manipulation library and identifies its source as its available documentation. See the upstream mirror's [header](https://github.com/libpixman/pixman/blob/master/pixman/pixman.h) and [COPYING](https://github.com/libpixman/pixman/blob/master/COPYING). Distribution of Pixman must retain its applicable copyright and permission notices.

## Motion Lab measurement

One sequential capture per backend on Linux x86-64 KVM, 5 visible AMD EPYC 9V74 CPUs, Go 1.27.5, SDL_VIDEODRIVER=offscreen, LIBGL_ALWAYS_SOFTWARE=1, 1160×780, 472 timed frames, 120 Hz simulated time. PNG writes are outside the timed interval. SDL2 and Pixman both used SDL2 OpenGL/llvmpipe (LLVM 19.1.7) presentation; SDL3 3.4.22 used its actual `software` renderer for both raster and presentation. Therefore the SDL3 comparison changes presentation too. `Raster` includes the Pixman clear, C triangle/mask compositing and some Go index preparation, but excludes the framebuffer upload and presentation; SDL does not expose a comparable raster-only timer here. Peak RSS is from `wait4` for the whole capture process, including graphics libraries and capture overhead.

| Renderer | Full frame median / p95 ms | Preparation median / p95 µs | Raster median / p95 ms | Peak RSS KiB |
|---|---:|---:|---:|---:|
| SDL2 OpenGL / llvmpipe | 0.678 / 1.604 | 10.656 / 40.901 | unavailable | 115680 |
| Pixman + SDL2 OpenGL / llvmpipe | 10.147 / 13.266 | 15.894 / 49.694 | 8.231 / 10.935 | 112224 |
| SDL3 software | 17.841 / 24.054 | 27.070 / 64.436 | unavailable | 112416 |

All three captured the scripted spring interruption, FLIP and pointer snap successfully. Each reported 100,860 bytes initial/layout SDL atlas uploads and zero new animation-frame atlas uploads. Pixman additionally uploaded 1,708,262,400 framebuffer bytes over the 472 timed frames. The values are single-run headless CI-style results, not physical GPU or Windows performance.

The matching `motion-lab.png` frames and original JSON reports are in [reference](reference/). Against SDL2, the Pixman frame differs at 24,509 of 904,800 pixels (5,112 differ by more than 16 in at least one RGB channel); SDL3 software differs at 37,491 (4,755 over 16). The important visible differences are along rounded boundaries and text/atlas edges, consistent with the missing interpolated fringe and different sampling; the matching large regions and positions do not establish general pixel equivalence. No claim is made that every discrepancy has been individually attributed.

The Pixman unified stress capture failed its 35-frame-in-580-ms app-stall threshold: in an uncontended rerun it presented 27 frames with 20 distinct positions and zero atlas upload bytes; a concurrent-build run produced 8 frames. The existing SDL2 baseline passed with 39 frames. Input and drawing continued, but the prototype is too slow for that fixture. Motion Lab itself completed its 480-step animation/input capture. No dirty-region comparison was performed.

## Reproduce

```sh
# With normal development dependencies and pixman-1 installed:
SDL_VIDEODRIVER=offscreen LIBGL_ALWAYS_SOFTWARE=1 go run ./cmd/motionlab -capture /tmp/voa-sdl2
SDL_VIDEODRIVER=offscreen LIBGL_ALWAYS_SOFTWARE=1 go run -tags pixman ./cmd/motionlab -capture /tmp/voa-pixman
# SDL3 3.4+ must be installed separately, see repository README.
SDL_VIDEODRIVER=offscreen go run -tags sdl3gpu ./cmd/motionlab -software -capture /tmp/voa-sdl3-software
SDL_VIDEODRIVER=offscreen LIBGL_ALWAYS_SOFTWARE=1 VOA_TEST_RENDERER=sdl2 go test -tags pixman -run 'TestNativeRenderer|TestPixman' -v ./internal/platform
SDL_VIDEODRIVER=offscreen LIBGL_ALWAYS_SOFTWARE=1 go run -tags pixman ./cmd/unified -capture /tmp/voa-pixman-stress
```

The software flag requests the SDL software renderer; Pixman still uses SDL2 for presentation. For this machine, Pixman 0.44.0 headers were unpacked under `/workspace/voa-tools/root` and SDL3 was built with only offscreen/dummy video drivers, so package paths and loader paths were set accordingly. The latter means the SDL3 run cannot speak to a physical display.

Default and Pixman-tagged `go test ./...`, `go test -race ./...`, `go vet ./...`, and `go build ./cmd/...` passed; lint produced no output, changed Go files were formatted, and `verify-scene.sh`, `verify-motion.sh` and `verify-atlas.sh` passed with their expected counterexample checks using tla-ts 0.0.22. The native Pixman renderer regression passed pixel, glyph, opacity, geometry and input checks; a separate test verifies rejection of rotated atlas text. The Pixman unified stress failure above remains unresolved. The base kitchen and behaviorlab fixtures passed; they do not use this retained-motion Pixman path.
