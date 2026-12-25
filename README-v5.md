# Signal UI v5 — render thread isolation

Native Linux thread-isolation experiment on the existing Go signals, motion and glyph-atlas renderer. No browser, no new Go dependencies, same SDL2/Cairo/HarfBuzz/librsvg/GObject development libraries as prior versions. Use Go 1.27 and CGO.

Application state is created and advanced on a locked OS thread. The renderer, SDL event loop, GL context, retained scene, motion tracks and frame clock are owned by a separate locked OS thread (the platform/window thread). Renderer and application do not share mutable nodes. A one-slot atomic mailbox carries immutable, scalar full snapshots with monotonically increasing revision and animation generation; status-only changes don't restart a running animation. Consumers can skip intermediate revisions safely for this particular snapshot contract, not for arbitrary incremental commands. Runtime signals never execute in the renderer. Renderer performs its own layout and native presentation; this is a scoped prototype, not a general serialized cross-thread scene API.

The deliberate app stall is CPU work for 1.2 real wall-clock seconds with a checksum. The renderer polls the mailbox, advances a monotonic clock and paints at a 120 Hz target while the app thread cannot process jobs. Native UI input enqueues requests without waiting. The same renderer-owned timeline continues after the app publishes recovery. The app state badge is real, not a video overlay.

## Reproduce

    go test -race ./...
    go vet ./...
    go run ./cmd/isolation
    SDL_VIDEODRIVER=offscreen go run -tags legacysdl ./cmd/isolation -out artifacts/bench
    SDL_VIDEODRIVER=offscreen go run -tags legacysdl ./cmd/isolation -out artifacts/probes -probes
    SDL_VIDEODRIVER=offscreen go run -tags legacysdl ./cmd/isolation -out artifacts/clip -video
    python3 check_probes.py artifacts/probes/isolation.json
    bash model/verify-isolation.sh

Benchmark, probe readbacks and video are separate runs. PNG readback and compression are intentionally excluded from the clean benchmark. The video is captured approximately 15 times per second; variable frame capture times are used to make a 30 fps encoded clip; video cannot demonstrate 120 fps. Actual native render frame times are logged separately. The capture itself slows the renderer and is not a performance benchmark.

## Measured final run

- App CPU stall: 1,200.001 ms; app thread 203, render thread 199.
- 143 native presentation calls during stall; 127 distinct integer motion positions. 119.2 frames/s on average.
- Median interval 8.16 ms, p95 10.96 ms, maximum gap 24.07 ms. Median render call 0.84 ms. Zero motion atlas uploads.
- Native race-enabled run: 142 frames during stall, different thread IDs, no race detector report.
- Separate readback run: five actual PNGs while app blocked; each successive pair differed in the moving layer area. Probe-induced readback delays are separate from the clean benchmark.
- Device: Mesa llvmpipe OpenGL CPU driver, not actual GPU or visible monitor scanout. These are native presentation call completions and pixel readbacks, not hardware display frame timing.
- TLA-ts bounded mailbox model: 15 distinct baseline states, stale replay mutant rejected. Deliberately false NoBusyFrames property gives a reachable baseline trace where rendering progresses during a stall; the deliberately blocked renderer passes that false property (12 states), demonstrating the missing behavior. This is an existence witness, not a scheduler liveness proof. Real app/renderer timing is tested independently.

Limitations: this experiment uses a scalar immutable snapshot, not serialized arbitrary layouts/actions/resources; no cross-thread device-loss/rebuild handling, queue cancellation for every event type, or platform verification beyond Linux. The renderer has no dependency on the stalled app thread for animation frames, but can still compete for CPU/GPU resources, be preempted by the OS, or stall on driver calls. Do not guarantee every frame at 120 Hz.
