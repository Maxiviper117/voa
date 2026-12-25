# Optional Blend2D CPU renderer

The `sdl3gpu,blend2d` build tags retain an explicit comparison backend. Normal
CPU rendering now uses the [Voa-owned CPU renderer](own-cpu-renderer.md). SDL2
remains the default window integration; hardware GPU selection is unchanged. `AtlasRenderer.UseBlend2D(n)`
must be called before preparing an atlas, on an SDL **software** window. Motion
Lab, isolation and unified fixtures expose `-blend2d` and `-blend2d-workers`.
One worker uses Blend2D's synchronous context; 2–16 uses that total number of
threads. SDL handles windows, events and software presentation only; it does
not create a GPU renderer in this mode.

The retained scene, layout, hit testing, animation, shaping, SVG masks and
atlas packing remain shared. The [native shape-coverage path](shape-coverage.md)
emits disjoint pixel-area runs for rounded fills and strokes; Blend2D groups
these into retained shape commands and composites their constant-alpha integer
rectangles. It also composites tinted atlas images. The previous polygon mesh
remains available to verification benchmarks. Image sampling and channel
rounding need not be bit-identical across renderers. Unsupported geometry
fails rather than silently drawing incorrectly. Blend2D 0.21.3 does not implement affine `fill_mask`, so the
adapter caches premultiplied tinted glyph and icon images for affine blitting.
It bounds that variant cache at 4,096 entries or 32 MiB and evicts it as a
whole. The 1024×1024 mask atlas itself uses 1 MiB. The renderer redraws and
copies a full 4-byte-per-pixel frame to the SDL software texture on each
motion frame; this is CPU memory traffic, not a GPU upload. The older
`Window.Frame` dirty-region path remains Cairo-based. This is a prototype,
not a claim of full renderer parity.

## Linux build

Install the normal dependencies and SDL 3.4.22 as described in the README.
Install Git, CMake, Ninja and a C++17 compiler. These commands pin both source
revisions, build with Blend2D's JIT/SIMD enabled, and install outside the
repository. The zlib license notices for both projects are in
`third_party/notices/`.

```sh
prefix="$HOME/.local/voa-blend2d"
mkdir -p "$HOME/src/voa-cpu-deps"
cd "$HOME/src/voa-cpu-deps"
git clone https://github.com/blend2d/blend2d.git
git -C blend2d checkout --detach 58ca9460b4138af6e793184682e9324e0a8053b2
git clone https://github.com/asmjit/asmjit.git
git -C asmjit checkout --detach c5e044a02494a0f01c2399940b7cd50e59880d67
cmake -G Ninja -S blend2d -B build-blend2d -DCMAKE_BUILD_TYPE=Release \
  -DCMAKE_INSTALL_PREFIX="$prefix" -DCMAKE_INSTALL_LIBDIR=lib \
  -DASMJIT_DIR="$PWD/asmjit"
cmake --build build-blend2d
cmake --install build-blend2d
# Return to the Voa checkout, with SDL3's PKG_CONFIG_PATH set as in README.
export CGO_CXXFLAGS="-I$prefix/include"
export CGO_LDFLAGS="-L$prefix/lib"
export LD_LIBRARY_PATH="$prefix/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
make build-motionlab BACKEND=blend2d
./dist/linux-blend2d/bin/motionlab -blend2d -capture dist/bench-blend2d
VOA_TEST_RENDERER=blend2d SDL_VIDEODRIVER=dummy \
  go test -tags=sdl3gpu,blend2d -count=1 -v ./internal/platform
```

`-software` selects SDL3's own software rasterizer. `-blend2d` explicitly
selects Blend2D and implies a software SDL window. For a headless Linux test,
set `SDL_VIDEODRIVER=dummy`; it does not require Vulkan. A normal desktop build
needs the window system support described in the SDL3 section of the README.

## Windows amd64 build (not yet verified)

Use the README's MSYS2 UCRT64, Go, CMake and Ninja prerequisites. In PowerShell,
put `C:\msys64\ucrt64\bin` on `PATH`, then build the same pinned sources with
Ninja and the UCRT64 GCC toolchain:

```powershell
$env:Path = "C:\msys64\ucrt64\bin;$env:Path"
$deps = "$env:USERPROFILE\src\voa-cpu-deps"
$prefix = "$env:USERPROFILE\voa-blend2d"
New-Item -ItemType Directory -Force $deps | Out-Null
Set-Location $deps
git clone https://github.com/blend2d/blend2d.git
git -C blend2d checkout --detach 58ca9460b4138af6e793184682e9324e0a8053b2
git clone https://github.com/asmjit/asmjit.git
git -C asmjit checkout --detach c5e044a02494a0f01c2399940b7cd50e59880d67
cmake -G Ninja -S blend2d -B build-blend2d -DCMAKE_BUILD_TYPE=Release "-DCMAKE_INSTALL_PREFIX=$prefix" "-DASMJIT_DIR=$deps/asmjit"
cmake --build build-blend2d
cmake --install build-blend2d
# From the Voa checkout:
./windows/build.ps1 -SDL3GPU -Blend2DPrefix $prefix -Demos "motionlab isolation unified"
./dist/windows-blend2d/bin/motionlab.exe -blend2d -capture "$env:TEMP/voa-blend"
```

The Windows package also supports `-renderer auto`, `-renderer cpu` and
`-renderer gpu` in Motion Lab. See [renderer selection](../README.md#choose-a-renderer).
Keep the original benchmark flags for forced per-frame comparisons. The new
constructor may skip unchanged frames, which changes the measured workload.

## Measurements and repeatable checks

A sequential run on a cloud Linux x86-64 guest (AMD EPYC 7763, five visible
CPUs, no `/dev/dri`) used SDL 3.4.22, Blend2D 0.21.3 and Mesa 25.0.7. Motion
Lab was 1160×780, 480 scripted steps, 472 timed frames, with 120 matching PNG
captures. Presentation used SDL's dummy video driver for the two CPU paths and
the offscreen driver for the GPU-API paths. Therefore timings include the
different headless presentation implementations and are not physical-device
results. Process peak RSS and CPU time include initialization and PNG encoding;
frame times exclude PNG captures.

| Renderer | CPU preparation median | Frame median | Frame p95 | Peak RSS | Process user + system CPU |
| --- | ---: | ---: | ---: | ---: | ---: |
| SDL2 OpenGL / llvmpipe (software GPU) | 15.44 µs | 0.900 ms | 2.255 ms | 115,492 KiB | 18.98 s |
| SDL3 software rasterizer | 33.31 µs | 18.455 ms | 27.980 ms | 41,984 KiB | 17.84 s |
| Blend2D, one worker | 20.05 µs | 1.984 ms | 3.694 ms | 49,232 KiB | 7.40 s |
| Blend2D, two workers | 18.43 µs | 1.596 ms | 2.780 ms | 49,780 KiB | 6.80 s |
| SDL3 GPU API / Vulkan lavapipe (software GPU) | 6.80 µs | 10.475 ms | 15.459 ms | 114,016 KiB | 31.50 s |

Each backend reported zero atlas uploads during timed motion. Scene preparation
copied 25,215 mask bytes into Blend2D's CPU atlas; SDL paths transferred
100,860 RGBA atlas bytes. Blend2D copied 3,619,200 bytes per timed frame for
software presentation (1,708,262,400 total); PNG captures add further work not
included in that count. For the 1,000-logical-row unified fixture, Blend2D
retained 89 rows over updates, rebuilt the drawable once and passed the queued
input, stale-hit and resize checks. In the separate 1.2 s application stall,
it rendered 144 frames with 131 distinct positions, 8.29 ms median and 9.73 ms
p95 inter-frame gaps, and zero motion atlas uploads. These are observed runs,
not performance guarantees.

Against Blend2D, the 120 matched Motion Lab frames had RGB mean absolute error
0.00334/255 for both SDL2/llvmpipe and SDL3/lavapipe, with 0.213% of pixels
changed and 0.0019% differing by more than 10 in any channel (maximum 21).
SDL3 software differed by 0.631/255, 4.29% changed, and 2.02% over 10
(maximum 246). Inspection of the first frame shows a substantial portion on
one-pixel rounded panel borders: for example, the right and bottom edges of
panels produce different intermediate gray coverage values. Native regression
captures also exercise rotated, half-opacity geometry and text: across five
400×300 captures, Blend2D versus lavapipe has 0.0129/255 mean error, 0.094%
changed, 0.061% over 10, and maximum 50. The dedicated native test additionally
checks fractional clipping, a rotated clipped glyph, an SVG mask, rounded
corners, input and resize. These measurements do not establish universal pixel
parity or characterize every font and scale.

To repeat, build all three Motion Lab executables and run one process at a
time. For the Vulkan case install Mesa's Vulkan software driver and set
`VK_ICD_FILENAMES` to its `lvp_icd.json`; confirm the native test logs
`gpu vulkan`. Save each report in a separate directory:

```sh
make build-motionlab BACKEND=sdl2
make build-motionlab BACKEND=sdl3gpu
make build-motionlab BACKEND=blend2d
mkdir -p dist/cpu-bench
SDL_VIDEODRIVER=offscreen python3 tools/measure-process.py dist/cpu-bench/sdl2-process.json dist/linux/bin/motionlab -capture dist/cpu-bench/sdl2
SDL_VIDEODRIVER=dummy python3 tools/measure-process.py dist/cpu-bench/sdl3-process.json dist/linux-sdl3gpu/bin/motionlab -software -capture dist/cpu-bench/sdl3software
SDL_VIDEODRIVER=dummy python3 tools/measure-process.py dist/cpu-bench/blend-process.json dist/linux-blend2d/bin/motionlab -blend2d -capture dist/cpu-bench/blend2d
SDL_VIDEODRIVER=dummy python3 tools/measure-process.py dist/cpu-bench/blend2-process.json dist/linux-blend2d/bin/motionlab -blend2d -blend2d-workers 2 -capture dist/cpu-bench/blend2d2
SDL_VIDEODRIVER=offscreen python3 tools/measure-process.py dist/cpu-bench/lvp-process.json dist/linux-sdl3gpu/bin/motionlab -capture dist/cpu-bench/lavapipe
# tools/compare-frames.py requires Python Pillow and NumPy.
python3 tools/compare-frames.py dist/cpu-bench/lavapipe/frames dist/cpu-bench/blend2d/frames
SDL_VIDEODRIVER=dummy make run-isolation BACKEND=blend2d ARGS="-blend2d -out dist/cpu-bench/stall"
SDL_VIDEODRIVER=dummy make run-unified BACKEND=blend2d ARGS="-blend2d -capture dist/cpu-bench/unified"
```

Native renderer tests can keep the screenshots by setting
`VOA_TEST_CAPTURE_DIR` to a different directory per run. Use
`VOA_TEST_RENDERER=sdl2` with `-tags legacysdl`, `sdl3software` with `-tags=sdl3gpu`,
`sdl3gpu` with that tag and lavapipe configured, or `blend2d` with both tags.

## Baseline instrumentation (work in progress)

The Motion Lab report can now separate Blend2D geometry submission (which can
execute raster work synchronously or queue it), `BLContext::end` (including
worker completion), the full-frame SDL texture update, SDL draw submission,
explicit SDL renderer flush, and present. These are elapsed wall times, not
CPU thread time, and the stages need not sum to the externally timed frame:
scene/motion preparation and other overhead remain outside those categories.
The explicit flush moves any SDL queued rendering out of present, so compare
this instrumented baseline with the same instrumentation and driver settings.
`-capture DIR -no-frame-capture` runs the same scripted 472 timed frames and
writes the report without interleaved PNG encoding. The texture update still
copies a fully initialized 1160×780×4 image each frame; no retained contents
of an SDL locked texture are assumed.

For the planned incremental path, [Lite XL's renderer documentation](https://lite-xl.com/developer-guide/advanced-topics/how-renderer-works/)
describes replaying ordered commands for changed cells; its grid hashes
commands, not pixels. [Vello's architecture](https://github.com/linebender/vello/blob/main/ARCHITECTURE.md)
describes tiled sparse strips and explicit coverage near edges. The
[ImGui software renderer](https://github.com/emilk/imgui_software_renderer/blob/master/src/imgui_sw.cpp)
illustrates a general triangle and texture rasterizer with fixed-point edge
arithmetic. These are design references, not evidence that Voa already
implements their approaches. The retained-tile experiment and its remaining
limitations are described below.

A first instrumented baseline on this task's Linux cloud guest (Intel Xeon
Platinum 8573C, five visible CPUs) used the pinned SDL 3.4.22 headless build,
Blend2D 0.21.3, SDL `dummy`, 1160×780 and six sequential processes. Each
process warmed up eight frames and timed 472 scripted frames with PNG capture
disabled. Times are milliseconds; each number is the range of the three
per-trial statistics, not a pooled percentile. Peak RSS includes initialization.

| Workers | Frame median | Frame p95 | Raster submission median | Context end median | Texture update median | SDL flush median | Present median | Peak RSS KiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 2.493–2.769 | 4.655–5.560 | 1.146–1.269 | 0.002 | 0.301–0.311 | 0.894–0.922 | 0.005–0.006 | 42,276–42,360 |
| 2 | 2.098–2.693 | 5.308–5.407 | 0.234–0.282 | 0.597–0.694 | 0.289–0.352 | 0.787–1.051 | 0.005–0.006 | 42,596–42,916 |

Submission includes synchronous rasterization with one worker and can overlap
worker execution with two; it must not be interpreted as queue overhead alone.
The total is measured independently around the actual entry point. Each frame
copied 3,619,200 bytes to the SDL texture. This headless baseline cannot be
compared directly with a physical Windows display or GPU. It does not measure
incremental rendering or establish a dirty-area crossover.

```sh
# After installing the pinned dependencies above and setting their environment:
make build-motionlab BACKEND=blend2d
mkdir -p dist/baseline
for workers in 1 2; do
  for trial in 1 2 3; do
    SDL_VIDEODRIVER=dummy python3 tools/measure-process.py \
      "dist/baseline/w${workers}-${trial}-process.json" \
      dist/linux-blend2d/bin/motionlab -blend2d -blend2d-workers "$workers" \
      -capture "dist/baseline/w${workers}-${trial}" -no-frame-capture
  done
done
```

## Retained-tile experiment (incomplete)

`-tiled` on Motion Lab, unified, or isolation selects an optional retained
64×64 tile path; `-verify-tiles` additionally repaints the complete frame and
compares all premultiplied bytes on every frame. Existing backend defaults do
not change. The tile path records individual painter-ordered primitives and
compares exact command sequences for every tile, considering both the old and
new frame. Changed tiles replay their intersecting background and layers. It
keeps a backing image, updates only changed texture rectangles using
`SDL_UpdateTexture`, and forces a complete redraw after atlas uploads or
recreating the drawable. It does not use `SDL_LockTexture`. Opaque,
integer-aligned rectangles use Blend2D's rectangle operation; other supported
geometry uses the existing Blend2D polygon and cached tinted-glyph blit paths.

The original scratch render had an eight-pixel halo because clipping exactly on the tile
boundary changed Blend2D antialiasing by one channel value in Motion Lab. The
halo and supported geometry have **not** been proven correct for all inputs;
run the full-frame oracle for new workloads. The original implementation retained and
replayed tiles serially, allocated command vectors, and did not have direct
CPU glyph/rectangle compositing, a rounded-corner cache, a measured crossover
or parallel tile compositing. The rectangle experiment below is a later addition; the other items remain outstanding. Unsupported geometry has the same error behavior
as the existing Blend2D adapter, not a general fallback. It is not ready to
replace the default backend.

On the same Intel Xeon Platinum 8573C guest, SDL dummy driver, 1160×780,
three sequential capture-free processes per mode (eight warmup, 472 timed),
the following ranges are per-trial medians and p95s, in milliseconds:

| Mode | Workers | Median | p95 | Peak RSS KiB |
| --- | ---: | ---: | ---: | ---: |
| Full Blend2D | 1 | 2.335–2.482 | 3.992–4.758 | 42,180–42,328 |
| Full Blend2D | 2 | 2.121–2.281 | 3.329–5.436 | 42,424–42,740 |
| Retained tiles | 1 | 3.816–4.484 | 5.845–15.407 | 43,620–43,876 |
| Retained tiles | 2 | 4.197–4.722 | 7.267–8.076 | 44,292–44,408 |

The full path uploaded 1,708,262,400 bytes across timed frames; tiles uploaded
75,022,336 bytes (18,755,584 dirty pixels, about 4.39% of full-frame pixels).
The one-worker tile render/replay median was 2.20–2.63 ms and texture update
median 0.005 ms, versus full submission 1.07–1.17 ms and upload 0.287–0.296 ms.
The tile experiment is slower despite the copy reduction; the 1 ms goal is not
met. SDL flush and present still run each frame. The distinct timing stages in
this path differ from full Blend2D: tile recording is in submission and tile
comparison, scratch rendering and worker completion are in context end.

The Motion Lab oracle passed all scripted frames, including rotation and
opacity. A separate run compared 120 captured frames against the unmodified
full Blend2D path: zero RGB pixels differed. The native tiled test additionally
checks movement and old bounds, overlapping layers and z-order, deletion,
rotation, atlas updates and resize. `model/verify-tiles.sh` checks a finite
abstract damage model using tla-ts and confirms counterexamples for two
intentionally broken damage rules; it is not a proof of the C++ implementation.
The 1.2-second isolation fixture rendered 141 frames, 112 distinct positions,
8.29 ms median and 10.37 ms p95 gaps. The 1,000-row unified fixture **failed**
its minimum 35-frame stall threshold twice without verification (34 and 31
frames); with verification it rendered 24. Its later resize checks therefore
were not reached in that fixture. The standalone native resize test passed.

Reproduce after setting the Blend2D/SDL paths shown earlier:

```sh
SDL_VIDEODRIVER=dummy VOA_TEST_RENDERER=blend2d go test -tags=sdl3gpu,blend2d -count=1 -v ./internal/platform
PATH="/path/to/tla-ts/node_modules/.bin:$PATH" bash model/verify-tiles.sh
make build-motionlab BACKEND=blend2d
SDL_VIDEODRIVER=dummy dist/linux-blend2d/bin/motionlab -tiled -verify-tiles -capture dist/tile-verify -no-frame-capture
# Omit -verify-tiles for timing; it does a complete extra repaint each frame.
SDL_VIDEODRIVER=dummy dist/linux-blend2d/bin/motionlab -tiled -capture dist/tile-timing -no-frame-capture
```

## Batched tile replay follow-up

The current experiment bins the old and new ordered commands by tile, compares
those exact sequences, and repaints the bounding rectangle of all dirty tiles
(with the same halo) once per frame. It copies only dirty tile interiors back
to the retained image. This avoids one Blend2D context and full command replay
per tile; command vector storage is also reused across frames. Disconnected
dirty tiles may have a large common bounding box, so this can rasterize much
more than the dirty area. Blend2D may use its worker threads inside the single
context; independent parallel tile compositing is not implemented.

With the same guest, dummy driver, resolution, warmup and 472-frame workload as
above, three sequential capture-free processes per setting produced:

| Mode | Workers | Median ms | p95 ms | Peak RSS KiB |
| --- | ---: | ---: | ---: | ---: |
| Full Blend2D | 1 | 2.318–2.523 | 3.372–5.456 | 42,332–42,824 |
| Full Blend2D | 2 | 2.070–2.090 | 3.079–3.433 | 42,252–42,916 |
| Batched tiles | 1 | 1.880–1.934 | 2.844–3.051 | 44,676–44,772 |
| Batched tiles | 2 | 1.922–1.968 | 2.807–3.157 | 44,416–44,576 |

For one-worker tiled frames, per-trial median recording was 0.365–0.376 ms,
damage binning/comparison 0.365–0.367 ms, scratch submission/rasterization
0.046–0.047 ms, context end 0.001 ms, tile copying 0.004 ms, texture update
0.005 ms and SDL flush 0.825–0.834 ms. Synchronous rendering can occur during
submission; with two workers, median submission was 0.029–0.030 ms and context
end was 0.075–0.094 ms. The internal stages exclude the cost of creating their
timing values and do not exactly sum to total time. All frames together still
updated 75,022,336 texture bytes. These runs suggest an improvement for this
particular workload, not a general crossover or sub-1 ms result.

The 1,000-row unified fixture, which previously missed the stall threshold,
completed once with 45 frames during the stall, 29 distinct positions, no
atlas uploads, and passed its subsequent resize and stale-input checks. Three
subsequent sequential runs passed with 38, 38 and 41 frames. These headless
runs do not prove the threshold will always pass. The
full-repaint oracle and native damage test remain required. The later
rectangle and damage-sweep experiment is described below.

## Direct rectangle and damage sweep decision

The tiled adapter has an experimental scalar direct opaque-fill path for a
trailing painter-order run of integer-aligned axis-aligned rectangles. After
the Blend2D context joins, it writes packed opaque pixels into the target; it
therefore does not reorder a rectangle ahead of any later glyph or shape.
Unsupported, translucent, fractional and rotated shapes still use the existing
Blend2D adapter. The test checks direct fills, overlapping rectangles, movement,
translucent fallback and full-repaint pixel parity. This is not a general
premultiplied-alpha compositor. `VOA_TILE_DIRECT=1` enables it; it is **off by
default** because measurements below did not show a reliable benefit. No SIMD
was added. On Motion Lab, no commands qualified for the trailing-run fast path.

`cmd/tilebench` exercises the native scene renderer and presentation path with
an idle frame, a blinking 2×20 caret, moving opaque rectangles, 30 visible text
rows moving as a scroll proxy, and actual drawable recreation. It is synthetic:
the scroll case is not the 1,000-row unified fixture. Each setting below used
three sequential one-worker processes on the same Intel Xeon 8573C guest and
SDL dummy driver, 1160×780, 10 warmup and 100 measured frames per case (10
resize samples). Values are ranges of process medians in milliseconds; dirty
percentages are measured tile pixels over full-frame pixels:

| Case | Dirty area | Full Blend2D | Tiled, partial only | Tiled, adaptive | Adaptive with direct fill |
| --- | ---: | ---: | ---: | ---: | ---: |
| Idle | 0% | 1.745–1.847 | 1.064–1.093 | 1.030–1.048 | 1.060–1.170 |
| Caret | 0.5% | 1.646–1.760 | 1.070–1.173 | 1.018–1.114 | 1.053–1.165 |
| 256 square | 11.3% | 1.740–1.780 | 1.212–1.283 | 1.154–1.295 | 1.282–1.400 |
| 512 square | 36.7% | 1.780–1.810 | 1.709–1.782 | 1.650–1.722 | 1.880–2.041 |
| 768 square | 71.7% | 1.866–1.889 | 2.284–2.559 | 1.945–2.276 | 2.612–2.855 |
| Full damage | 100% | 1.976–2.004 | 2.738–2.806 | 2.157–2.362 | 2.921–3.165 |
| Scroll proxy | 27.2% | 1.870–2.027 | 2.145–2.259 | 1.944–2.058 | 1.826–2.137 |
| Resize | ~100% | 5.937–6.499 | 4.093–5.953 | 4.264–6.161 | 3.178–6.527 |

The direct path executed 50 fills in each caret trial and 100 in each rectangle
trial; it executed none in the scroll case. Its small-case timing ranges overlap
and it was slower for large fills. The partial-only path's observed crossover
against full Blend2D lies between 36.7% and 71.7% dirty area in this sweep.
The tiled path therefore defaults to a conservative full backing-image repaint
at 70% dirty area. The measured adaptive 71.7% and 100% cases improve on the
partial-only cases, but remain slower than the separate full backend, and p95
can still regress. This threshold is an experiment tied to this workload and
host, not a universal optimum. `VOA_TILE_FULL_THRESHOLD=100` disables the
crossover fallback for comparison; 0–99 selects a percentage. Uploads remain
limited to damaged tiles, including after a full backing repaint.

The 472-frame Motion Lab runs, one worker and three sequential trials, measured
2.317–2.362 ms median for full Blend2D, 1.801–2.089 ms for adaptive tiles with
direct fills off, and 1.969–2.204 ms with them enabled. There were zero direct
fills in that workload, so that comparison does not measure fill performance.
A separate oracle run compares every tiled frame byte-for-byte against a full
repaint, and a separate 120-frame capture compares RGB against full Blend2D.
The clipping halo remains an unproven limitation for arbitrary geometry; the
adapter rejects unsupported mesh formats as before rather than providing a
general fallback.

Independent tile parallelism and a rounded-corner cache were not added: the
prior two-worker Motion Lab trials did not show an advantage over one worker, and
this sweep shows substantial fixed SDL flush and damage/recording costs, with
no evidence yet that those additions would offset their complexity. Rounded
shape costs and allocation counts have not been isolated, so this is a bounded
engineering decision, not a claim that either technique cannot help elsewhere.
Do not replace the default renderer based on this headless Linux experiment.

```sh
make build-tilebench BACKEND=blend2d
SDL_VIDEODRIVER=dummy VOA_TILE_DIRECT=0 dist/linux-blend2d/bin/tilebench -mode full
SDL_VIDEODRIVER=dummy VOA_TILE_DIRECT=0 VOA_TILE_FULL_THRESHOLD=100 dist/linux-blend2d/bin/tilebench
SDL_VIDEODRIVER=dummy VOA_TILE_DIRECT=0 dist/linux-blend2d/bin/tilebench
SDL_VIDEODRIVER=dummy VOA_TILE_DIRECT=1 dist/linux-blend2d/bin/tilebench
SDL_VIDEODRIVER=dummy VOA_TILE_DIRECT=1 dist/linux-blend2d/bin/tilebench -verify -samples 3
```

With adaptive repaint and direct fills disabled, three final 1,000-row unified
runs passed with 47, 51 and 44 stall frames (threshold 35), including subsequent
resize and stale-input checks. The separate 1.2-second isolation run rendered
138 frames with 125 distinct positions, 8.24 ms median and 12.45 ms p95 gaps.
These are headless observations; earlier unbatched failures remain recorded
above. The abstract TLA-ts model now also includes full repaint as an action.

For the damage sweep, the median of the three per-process p95 values (ms) was:

| Case | Full | Partial only | Adaptive | Adaptive + direct |
| --- | ---: | ---: | ---: | ---: |
| Idle | 2.616 | 1.562 | 1.577 | 1.556 |
| Caret | 2.474 | 1.596 | 1.651 | 1.850 |
| 256 square | 2.611 | 1.919 | 1.767 | 2.824 |
| 512 square | 2.624 | 2.536 | 2.646 | 2.731 |
| 768 square | 2.920 | 3.350 | 4.017 | 5.048 |
| Full damage | 2.736 | 3.944 | 5.366 | 4.484 |
| Scroll proxy | 2.876 | 3.040 | 3.184 | 2.935 |
| Resize | 7.317 | 7.132 | 6.080 | 7.238 |

These p95 values are not pooled across processes; each resize trial has only ten
samples and the tail estimate is correspondingly weak.
