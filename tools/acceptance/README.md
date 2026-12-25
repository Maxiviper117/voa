# Native acceptance pages

[AgNesse](https://github.com/unclebob/agnesse/tree/26854c97c2a4f9b92915052eefc0ec64ac351399)
runs executable Markdown against measurements from Go tests. It is a test-only
companion to Go regressions and TLA-ts models. No application imports it.

## Run on Windows

Use Python 3 with the command `python`, Java 21 with `java` on PATH, and the
[combined SDL3 and Blend2D build prerequisites](../../docs/cpu-renderer.md).
Run from the repository root in an interactive desktop session with hardware
GPU support. Set `$prefix` to your Blend2D installation directory.

~~~powershell
./windows/build.ps1 -SDL3GPU -Blend2DPrefix $prefix -Demos behaviorlab
python tools/acceptance/run.py Borders
python tools/acceptance/run.py Borders --negative-control
~~~

Use the same shell so the SDK paths from the build remain available. If you
already configured the combined Go build environment, only the Python commands
are needed. The runner downloads the [20261120 standalone JAR](https://github.com/unclebob/agnesse/releases/tag/20261120)
and upstream Python Slim server at commit 26854c97c2a4f9b92915052eefc0ec64ac351399.
It checks both SHA-256 pins on every run. Slim uses standard input and output.
Only run trusted pages and fixtures, since pages can launch commands.

## What passes

[The Borders page](../../demo/pages/Specs/Borders.md) checks eight combinations
of backend and device-pixel scale. The Go probe renders fresh native frames,
captures pixels, computes maximum per-corner mean absolute coverage error,
and samples the transparent center and focus ring once per backend. The
overlay measurements repeat across that backend's four scale rows. The probe
scales geometry without changing desktop DPI. An unavailable backend fails
the run. The Python fixture only reads measurements.

Each run prints its own directory under `artifacts/agnesse/` with PNGs,
backend JSON, a copy of the page and AgNesse's `results.json`. A normal run
requires 24 correct answers. The negative control changes only the copied
first CPU threshold from 0.04 to 0.001. It succeeds only if AgNesse rejects
that exact cell with 23 other correct answers. Exceptions and parser failures
fail both runs.

For another native probe, put its Markdown page in the Go package's `Specs/`
directory, register the package, test, output variable and answer count in
`PAGES`, and add a typed Slim adapter in `voa_fixture.py`. Keep measurement
and platform ownership in Go. Each page defines its own negative control.

## CPU presentation

`python tools/acceptance/run.py CPUPresentation` works with SDL2 in a headless
cloud environment. The readback target is an in-process oracle; it exercises
the actual Voa rasterizer and native-surface boundary, not an OS compositor.
Expect seven correct answers, or six correct and exactly one rejected full-
frame byte count with `--negative-control`. `CPUDesktop` uses the same seven
checks against an actual X11 MIT-SHM or Win32 DIB surface and must run on an
unobscured desktop; it fails if the native target cannot open. See
[the native CPU presenter docs](../../docs/native-cpu-presentation.md).

### Native window host

`python tools/acceptance/run.py WindowHost` runs 11 fresh native-host contract
checks (and `--negative-control` requires 10 correct and one deliberately
incorrect). This is the real C queue, wake and Voa CPU rasterizer with a
deterministic memory target, not an OS desktop capture. The separate
`TestNativeWindowHostDesktop` gate requires an actual visible Win32/X11
window; see [native window host](../../docs/native-window-host.md).

`python tools/acceptance/run.py CPUDeferred` verifies 10 measured backpressure
properties with the native CPU memory fixture. The negative control must reject
only the initial framebuffer byte count. This is not compositor acceptance.

`python tools/acceptance/run.py WaylandBuffers` exercises 16 native C
slot/configure/scale/release checks, plus the exact negative control. Compile
with the Wayland SDK; the memory fixture is separate from a real compositor.

`python tools/acceptance/run.py WaylandSeat` measures 17 native FIFO, pointer,
XKB composition, repeat and cursor admission properties with an explicit
protocol-equivalent fixture; the negative control rejects its pointer count.

`python tools/acceptance/run.py WaylandClipboard` checks 16 measured
clipboard contract properties. The fixture uses real nonblocking pipes, not a
real compositor selection exchange.

`python tools/acceptance/run.py WaylandDrop` measures 18 native drop properties
using real pipes and protocol-equivalent drag events, plus its negative control.

`python tools/acceptance/run.py WaylandGPUGeometry` checks 11 measured
configure/scale/staging properties. This is the C geometry fixture, not a
Wayland-presented GPU frame. Actual Vulkan work is checked by the separate
headless Vulkan tests; native Wayland WSI requires a real compositor.
