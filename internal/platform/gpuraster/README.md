# Experimental compute-native path rasterizer

This is a Linux/desktop OpenGL 4.3 compute **probe**; it is not yet the SDL
window backend. There are no external Go or painting-library dependencies.
EGL and GL entry points are loaded dynamically at runtime. Unsupported
platforms have a stub. Run the headless conformance tests on a physical GPU
before considering an SDL GPU backend port.

## Data flow

1. Go packs typed authored quadratic/cubic path commands in device space,
   style, conservative control-point bounds and ordered 8×8 tile membership.
   It does not flatten curves or generate coverage pixels on the CPU.
2. Each compute invocation owns one bounded adaptive subdivision stack
   and output edge slice, with FP64 coordinates and the existing 1/16-pixel
   flatness tolerance. A storage barrier separates subdivision and binning.
3. One invocation per subscanline finds its crossings, quantizes them to
   1/8-pixel sample-center indices, and sorts them. A saturating atomic
   reservation provides each subrow a disjoint compact crossing allocation.
   A storage barrier separates binning and painting.
4. Each 8×8 compute workgroup uses its 64 invocations to process the tile's
   64 subrows, loading integer crossings and counting full intervals.
   The shared row-coverage array is followed by a workgroup barrier; each
   invocation then composites its pixel in original draw order, with exact
   integer coverage and source-over rounding. A second workgroup barrier
   protects shared memory reuse. No FP64 arithmetic is required here.
5. The result is an opaque ARGB-packed R32UI GL texture. An image/storage
   barrier and completion fence precede the eight-byte status read; only
   successful non-overflow frames become valid. Actual framebuffer readback
   is a separate diagnostic operation. The context, programs, buffers and
   texture persist across frames; storage grows only as required.

The geometry upload includes conservative tile membership, so large bounds
can produce a larger transfer; it is not constant in the number of shapes.
The shader does not yet implement text, arbitrary scene-node effects,
presentation, or real swapchain synchronization. It renders the same
opaque-surface paths as the CPU experiment for the tested inputs.

## Hardware gating and bounds

`OpenAuto` falls back to the existing ownraster CPU compositor when GL 4.3
compute is unavailable, setup fails, or the GL renderer identifies as a
known software driver (llvmpipe, SwiftShader, etc.). A GL name alone is not
proof of physical hardware acceleration. Explicit `Open` permits a
software GL driver for conformance testing. If a compute frame exceeds its
edge/crossing budget, it never publishes a partial frame; `Canvas.Render`
recomposes the original commands through the CPU. A later valid compute
frame can recover.

Maximum edge storage is configured per shape. Compact crossing storage
allows an average of 16 crossings per row, bounded by the driver's storage
block limit. A single row over 256 crossings also falls back, bounding
insertion-sort work. The code checks texture/storage limits before use.
Input is validated for finite bounded coordinates and supported fill rules.
The owner thread and EGL current context are checked, and nested context
replacement is rejected.

No physical GPU was available in the cloud. The only tested compute
implementation is Mesa llvmpipe, which executes shaders on the CPU. The
prototype requires FP64 for subdivision and crossing arithmetic; the
consumer-GPU throughput and support concern remains for those stages, though
painting is integer-only. A portable fixed-point/FP32-with-exact-fallback
coverage representation needs separate regression tests, not reduced AA.

The native GL texture belongs to the headless context's share group. It
cannot be handed to an arbitrary SDL renderer. A production integration
needs the equivalent SDL GPU compute/storage shader pipeline for Vulkan,
D3D12 (and eventually Metal), device-affine resources, presentation
synchronization and physical-device measurements. On this software host,
the CPU SIMD rasterizer remains the appropriate default.

## Reproduction

With the repository's usual Go toolchain:

```sh
VOA_GPU_REQUIRED=1 LP_NUM_THREADS=2 GOMAXPROCS=2 go test -count=1 -v ./internal/platform/gpuraster
VOA_GPU_REQUIRED=1 LP_NUM_THREADS=2 GOMAXPROCS=2 VOA_GPU_BENCH=1 go test -count=1 -v ./internal/platform/gpuraster
VOA_GPU_REQUIRED=1 LP_NUM_THREADS=2 GOMAXPROCS=2 VOA_GPU_HEAVY=1 VOA_GPU_OUTPUT=/tmp/gpu-frame.png go test -count=1 -v ./internal/platform/gpuraster -run TestComputeFullHD
bash model/verify-gpu-crossings.sh
```

`VOA_GPU_REQUIRED=1` makes absence of a usable GL driver an error. Without
it, unavailable-driver conformance checks skip; packing and automatic CPU
fallback remain tested. `VOA_GPU_WIDTH`, `VOA_GPU_PATHS`, and `VOA_GPU_FRAMES`
configure the FullHD fixture. Benchmark timings include command packing,
upload, all compute passes, completion fence and status check; diagnostic
pixel readback is separately timed. CPU and compute output are compared
outside the timed intervals.

The sampled cloud run used virtual CPUs 0–2, 2 llvmpipe worker threads and
GOMAXPROCS=2. The 320×180 / 36-path scene, 12 warm frames per variant:
per-pixel FP64 38.98ms median; shared FP64 subrows 21.00ms; compact integer
crossings plus sample prefix 17.26ms; sorted integer intervals 7.46ms,
5.23× faster than the naïve GPU shader on this software driver. A separate
same-size comparison was 5.47ms compute versus 0.512ms ownraster CPU.

A separate 1920×1080 / 180-path scene (six timed frames, two warmup) gave
484.38ms median compute and 9.12ms scalar CPU (2 workers), with diagnostic
readback 1.79ms. All pixels were identical to ownraster in every frame.
Last geometry-and-tile upload totaled 577,628 bytes versus 8,294,400 bytes
for an opaque full-frame transfer, a reduction of approximately 93%.
These are not physical GPU performance measurements.

The bounded TLA-ts model verifies disjoint crossing reservations, required
phase barriers, no publication on overflow and no publication before fence.
Mode 0 explored 415 states; each of four intentional mutant modes
violated the invariant. This is a state-machine model, not an exhaustive
proof of shader numerics or native driver behavior.
