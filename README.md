# Voa

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Voa is an experimental native Go UI framework. Windows amd64 and Linux share the Cairo/FreeType glyph atlas, HarfBuzz shaping with Pango complex-script itemization, SVG masks, signals, behavior controllers and motion code. Native Win32/XCB hosting and Voa’s own CPU renderer are the default. Native Vulkan is enabled with the `nativevulkan` tag; SDL2/SDL3 are explicit legacy comparison builds.

## Writing an application

Start with [Studio](demo/pages/studio.go) and its [entry point](cmd/studio/main.go).
An `app.Program` supplies the initial model, a clone function, a typed feature
and a view. Call `app.Run(ctx, program)` to own the native window and present
committed scenes. Choose the renderer once in `program.Window.Renderer`.

[Workspace](cmd/workspace/main.go) demonstrates 1,200 projects, a paged list,
multi-selection, debounced search, a nested editor, settings and save recovery.
Run `go run ./cmd/workspace` after setting up native dependencies. Pass
`-capture dist/workspace-check` for scripted interactions against isolated
fixture data, including a deliberately lost save acknowledgment.

[Pulse](cmd/saas) is a desktop SaaS layout with sample subscription data.
Switch between six and twelve months, select a plan to filter subscriptions,
or search recent customers and open their invoices. Run
`make run-saas ARGS="-capture dist/saas-check"` for scripted native screenshots.
The demo runs locally without credentials or network access.

See [program ownership and testing](docs/program.md) for the transition,
effect, projection and replay contracts. Kitchen and Behavior Lab use controlled primitives. Tasks uses a keyed template.

## Build and run demos with Make

Install GNU Make and the native prerequisites for [Windows](#windows-amd64)
or [Linux](#linux). Run these commands from the repository root.

```sh
make help                          # Show the detected OS and available demos
make build                         # Build all demos
make run-saas                      # Open the Pulse subscription dashboard
make run-workspace                 # Launch the projects manager
make build-studio                  # Build just Studio
make run                           # Build and launch the kitchen sink
make run-behaviorlab               # Build and launch the behavior lab
make run-typebench ARGS="-projects"
make run DEMO=kitchen ARGS="-capture dist/kitchen-check"
```

Use `build-<name>` or `run-<name>` with any name from `make help`.
Make builds the SDL-free native CPU/Vulkan distribution by default using
`nativevulkan`. Linux builds go to `dist/linux-native/bin/`.
On Windows, Make calls [the PowerShell build](windows/build.ps1) to put
the selected executables and their DLLs in `dist/windows-native/bin/`. For a custom
MSYS2 location, use `make build MSYS2=D:/msys64`. The PowerShell environment
changes stay inside Make's child process.

## Windows amd64

Install Windows Go 1.27+ and [MSYS2](https://www.msys2.org/) at C:\msys64. In an MSYS2 UCRT64 terminal, install the native compiler, CMake and Ninja.

```sh
pacman -Syu
# If prompted, reopen UCRT64 and repeat pacman -Syu.
pacman -S --needed mingw-w64-ucrt-x86_64-{gcc,cmake,ninja,vulkan-headers}
```

From the repository root in PowerShell, run the following. Close each window to continue to the next command.

```powershell
.\windows\build.ps1
.\dist\windows-native\bin\kitchen.exe
.\dist\windows-native\bin\behaviorlab.exe
.\dist\windows-native\bin\unified.exe
```

For another MSYS2 location use `.\windows\build.ps1 -MSYS2 D:\msys64`. The script sets the current shell's PATH, CC, GOOS, GOARCH, CGO_ENABLED and cgo include and linker flags. It runs `go build -trimpath -tags nativevulkan -o dist/windows-native/bin/ ./cmd/kitchen ./cmd/behaviorlab ./cmd/unified`. The tested toolchain was Go 1.27.4 and UCRT64 GCC 15.2.0. No WSL or MSYS runtime is needed to launch these executables.

### Native shape rendering

Rounded fills, borders and focus rings use [native area coverage](docs/shape-coverage.md)
with device-pixel antialiasing rather than chord tessellation. The shared
shape path supports fractional placement, radius morphing and transformed
motion independently of the font and icon atlas.

### Native text

The GPU atlas and production Voa CPU painter share the font service: fast
HarfBuzz runs for simple text, Pango itemization (HarfBuzz/FriBidi/Fontconfig)
for mixed-direction and fallback scripts, and Cairo/FreeType grayscale
coverage. Each glyph cache entry includes its font identity and quarter-pixel
horizontal phase; the vertical baseline remains pixel-aligned. Optional
installed variable faces and fractional sizes use the itemized path:

```go
s, err := style.Style{Size: 13.5}.WithVariableFont("Installed Variable Family",
    style.FontAxis{Tag: "wght", Value: 550},
    style.FontAxis{Tag: "wdth", Value: 95},
)
```

Axes are canonicalized, actual support depends on the installed font, and the
legacy Cairo-only `Window.Present` fixture is not a variable-font path. Color
emoji rendering, multi-line editing/wrapping, accessibility navigation, and
native per-monitor DPI policy are outside this text feature. The default single-texture SDL/GPU path keeps its explicit cache
limits (it rejects exhaustion rather than evicting entries referenced by
retained draw commands). The production CPU renderer uses bounded immutable grayscale masks and
linear-light glyph composition without a fixed texture atlas. Optional
small-size outline darkening and device-matched RGB/BGR masks remain
research paths, not the production default. The native window
path now differentiates logical UI coordinates and physical drawable size
and invalidates font resources when display scale changes. A headless GPU
outline-glyph probe supports actual transformed quadratic paths and
linear-light composition; SDL device texture/fence integration remains
a separate production step. Physical monitor stripe order and native
multi-monitor Windows measurements remain unverified.

### Dependencies and deployment

The build checks the local pacman cache first and downloads missing UCRT64 archives from repo.msys2.org. [packages.sha256](windows/packages.sha256) pins the graphics packages and their dependencies. Keep the archives in `dist/windows-deps` for offline builds if the upstream versions become unavailable. Go, GCC, CMake (3.20+) and Ninja are separate build prerequisites.

The build compiles [libtiff 4.7.1](https://download.osgeo.org/libtiff/tiff-4.7.1.tar.gz) from pinned source with JBIG disabled. JBIG-compressed TIFFs are unsupported in this Windows bundle. The other TIFF codecs remain enabled. The script checks the required codecs and rejects JBIG imports across the packaged executables and DLLs.

For local testing, copy **the entire dist/windows-native directory**. Before sharing binaries, review the [Windows redistribution requirements](THIRD_PARTY_NOTICES.md#redistributing-binaries). Keep these paths together.

- `bin/` contains the executables and all 43 required non-system DLLs. [runtime.csv](windows/runtime.csv) pins the prebuilt DLLs and identifies the source archive for libtiff. Its DLL hash is blank until compilation.
- `runtime.csv` in the distribution records the actual SHA-256 of every DLL, including the locally compiled libtiff. The legacy SDL2 distribution (use `-SDL2Legacy`) imports SDL2.dll; native distribution excludes SDL. Other imports include libcairo-2.dll, libfreetype-6.dll, libharfbuzz-0.dll, libpango-1.0-0.dll, libpangocairo-1.0-0.dll, librsvg-2-2.dll, libgobject-2.0-0.dll and libfontconfig-1.dll.
- `LICENSE` and `THIRD_PARTY_NOTICES.txt` contain Voa’s MIT license and the notices generated for this build.
- `etc/fonts/fonts.conf` lets Fontconfig locate Windows fonts. The atlas uses Segoe UI and Consolas through FreeType. The native build probes Vulkan at runtime; explicit legacy builds use SDL.

### Verification

Run in the same PowerShell session after the build. Native captures open real windows and inject native events, so use an interactive desktop. The ordinary test suite uses explicit native CPU host fixtures where a desktop is unnecessary. For legacy comparison, build the SDL2Legacy SDK and pass `-tags legacysdl`. The unified fixture checks thread separation, stale input, resize and animation during an application stall.

```powershell
go test ./...
go test -race ./...
go vet ./...
.\dist\windows-native\bin\kitchen.exe -capture "$env:TEMP\voa-kitchen"
.\dist\windows-native\bin\behaviorlab.exe -capture "$env:TEMP\voa-behaviorlab"
.\dist\windows-native\bin\unified.exe -capture "$env:TEMP\voa-unified"
```

## Linux

On Ubuntu or Debian with Go 1.27+ and cgo enabled, run the following.

```sh
sudo apt install build-essential libvulkan-dev libwayland-dev libx11-dev libxcb1-dev libxcb-shm0-dev libxcb-randr0-dev libxcb-xkb-dev libxcb-xinput-dev libxcb-imdkit-dev libxkbcommon-dev libxkbcommon-x11-dev xkb-data libcairo2-dev libfreetype6-dev libharfbuzz-dev libpango1.0-dev librsvg2-dev libglib2.0-dev
go run -tags nativewayland,nativevulkan ./cmd/kitchen
go run -tags nativewayland,nativevulkan ./cmd/behaviorlab
# Actual native desktop capture
go run -tags nativewayland,nativevulkan ./cmd/kitchen -capture /tmp/voa-kitchen
```

The default Linux make build includes native Wayland and X11 with qualified Vulkan / Voa CPU selection. A Wayland session prefers the [native Wayland host](docs/native-wayland.md), including text-input-v3 and client-side decorations. Use `BACKEND=wayland` for explicit Wayland CPU, `BACKEND=wayland-gpu` for explicit Wayland with Vulkan available, or `BACKEND=x11` for a strict X11 build. Real compositor/physical device acceptance remains separate from the native fixtures.

See the [component gallery](README-kitchen.md) and [behavior lab](README-behaviors.md) for details.

For headless verification, `go test ./...` uses the production rasterizer with explicitly constructed native C host and memory presentation fixtures. These tests do not prove visible desktop behavior. The capture commands above require a real desktop.

## Packages and ownership

`ui` provides constructors and composition. `behavior` contains deterministic
interaction controllers. `signal` owns reactive state, derived values, effects,
scopes and batching; `ui` retains its existing scope and text-binding adapters.
`style` resolves native utility classes and slot overrides, while `motion`
contains animation math. These are native rendering primitives, not CSS or a DOM.

Renderer-neutral scene values, retained nodes and identity/version contracts live
in `internal/scene`; published snapshots must be treated as immutable. The
mailbox in `internal/runtime` serializes snapshots to isolate their ownership,
and its ordered event queue has one producer. `internal/layout` measures and
arranges retained trees. `internal/render` coordinates scene presentation and
depends on scene and platform. `unified` exposes low-level renderer and transport adapters for instrumentation.

`internal/platform` owns SDL, Cairo, HarfBuzz and cgo handles and the locked OS
thread. `ui` exposes aliases and thin adapters for the existing window and
atlas APIs. Windows and Linux use the same implementation and build tags. Icon
assets and their third-party notices are in `internal/icons/assets`; copies of
the notices also remain at their former `ui/icons` location.

The application API is `app.Program`. The former `ui.NewBoard` and
`unified.NewApp` are retired. The signal comparison and isolation driver
are private to `demo/fixtures` and run through `tasks -report` and `unified`.
Interactive Tasks uses the typed program. Motion Lab, isolation and type
benchmarks exercise renderer mechanics directly.

## Choose a renderer

For an application, set `program.Window.Renderer` to `ui.Auto`, `ui.CPU` or `ui.GPU`.
For low-level renderer fixtures, use the paired constructor on the render thread. It owns the OS thread until
the window closes. Keep the same window and atlas across scene revisions.

```go
w, atlas, err := ui.OpenRenderer("Voa", 1160, 780, ui.Auto)
if err != nil {
    return err
}
defer w.Close()
defer atlas.Close()
// Pass w and atlas to unified.NewRenderer, or prepare and draw an atlas scene.
```

- With the `nativevulkan` tag, `ui.Auto` first tries native Vulkan on its native host.
  The legacy SDL3 path tries SDL3's native GPU choice (Direct3D 12 or Vulkan), checks
  the adapter name and creates the motion pipeline. It accepts recognized
  integrated adapters and rejects known software renderers and unknown names.
  This name check is a heuristic. Fallback uses Voa's own retained CPU raster
  renderer on SDL2 or SDL3.
- `ui.CPU` selects Voa's production software rasterizer without requiring the
  SDL3 or Blend2D build tags. See [own CPU renderer](docs/own-cpu-renderer.md).
  Opt into direct X11 shared-memory or Win32 DIB presentation with
  `VOA_CPU_PRESENT=auto` (SDL fallback) or `VOA_CPU_PRESENT=native` (required).
  See [native CPU presentation](docs/native-cpu-presentation.md). Linux needs
  `libx11-dev libxcb1-dev libxcb-shm0-dev libxcb-randr0-dev libxcb-xkb-dev libxcb-xinput-dev libxcb-imdkit-dev libxkbcommon-dev libxkbcommon-x11-dev xkb-data` as well as SDL development headers.
- `ui.GPU` requires `nativevulkan` or the legacy `sdl3gpu` tag and reports initialization or device failure.
  Low-level constructors and explicit legacy benchmark flags remain available
  for comparisons; ordinary application and demo selection uses `ui.Auto`.

On SDL3, keep polling input and check `w.NeedsRedraw()` before waiting idle.
Expose, restore, resize and renderer events invalidate the last presentation.
Call `PrepareMotionScene` after changing layout, style or contents. Pass
`layout=true` to `Frame` for geometry changes. An unchanged valid frame can
skip both drawing and presentation. Captures always redraw. The renderer
never depends on backbuffer contents after a present.

On SDL-reported device loss or a native render error, Auto can rebuild from
the retained root on the same window and retry on software. Recovery does
not migrate back to the GPU. Handle returned errors by closing the pair.
A driver hang or process termination cannot be recovered this way.

Run Motion Lab with `-renderer auto` (the default), `cpu` or `gpu`.
For explicit comparison with the optional [Blend2D build](docs/cpu-renderer.md#windows-build),
use `-blend2d -tiled`; use `-legacy-native` for the old SDL geometry path.
In a configured native build environment with hardware and both dependencies,
set `VOA_TEST_SELECTION=1` and run
`go test -tags=sdl3gpu,blend2d -count=1 ./internal/platform`.
Run `tla -config model/renderer.cfg model/Renderer.tla` with tla-ts.

## Native Android applications (debug APK)

Voa runs its own typed Go `app.Program`, controls, layout and CPU renderer
on an Android SurfaceView. Android supplies lifecycle, input, clipboard,
native glyph masks and supported accessibility semantics; no SDL or WebView
is required. Register a fresh program factory in your own Go main package
using `android.Register` in `init`, then run:

```sh
go run github.com/Maxiviper117/voa/cmd/voa-android \
  -id com.example.counter -label "My Counter" -out ./dist/android
```

See the [Android toolchain instructions and standalone counter example](tools/android/README.md#package-your-own-go-application-android-api-31).
The packager cross-links actual ARM64 and x86-64 libraries into an aligned,
debug-signed API-31+ APK with your own application ID. Actual emulator/device,
TalkBack, release packaging and Android GPU acceptance remain outstanding.
Android accepts explicit generic system families, verifies exact named system
families on API 34+, and requires native face/range proof for requested variable
axes; see [the Android font contract](internal/platform/androidfont/README.md#explicit-family-and-variation-requests).
Bundled custom fonts and color glyphs are separate work.

## Native text input transactions

The shared editor accepts exact Unicode transactions, including explicit empty
commits, UTF-16-relative post-commit cursor positions, and independent composing
ranges. Opt-in surrounding text is bounded; private editors do not expose it.
Native adapters with absolute selection or replacement APIs address the exact
presented context revision and generation. Marking existing text does not
change the committed value or selection, and a commit replaces the marked
range instead of unioning it with selection. Explicit successor ranges are
validated atomically before publishing the model or rendering the preedit.
See [the editor contract](internal/scene/IME.md) for native adapter rules.
The [shared native owner](internal/platform/imeowner/README.md) supports synchronous UTF-16 query shadow, nested batches, and exact presented actor receipt without speculative model writes. The shared contract is also used by the Android native host; platform runtime acceptance requires actual device testing. Native macOS host integration remains pending.

## Experimental SDL3 GPU backend

Use `BACKEND=sdl3gpu` with any Make build or run target. The `sdl3gpu` Go
build tag selects a separate native adapter. Accelerated windows use
[SDL_CreateGPURenderer](https://wiki.libsdl.org/SDL3/SDL_CreateGPURenderer)
and require a working GPU device. Explicit software windows still use
software rendering. Each executable links one SDL version.

On Windows the existing build prerequisites suffice. Make downloads the
checksum-pinned SDL 3.4.22 MinGW archive and packages `SDL3.dll` in
`dist/windows-sdl3gpu/bin/`. For PowerShell use
`./windows/build.ps1 -SDL3GPU -Demos motionlab`. Keep this distribution
separate from `dist/windows/`.

On Linux install SDL 3.4+ development files with `pkg-config` metadata
and a Vulkan driver alongside the other graphics prerequisites. To build
the tested SDL version locally on Ubuntu with X11, run the following
from the repository root.

```sh
sudo apt install curl cmake ninja-build pkg-config libx11-dev libxext-dev libxrandr-dev libxcursor-dev libxi-dev libxfixes-dev libxss-dev libxtst-dev libvulkan1
prefix="$HOME/.local/voa-sdl-3.4.22"
work=$(mktemp -d)
(
  set -e
  cd "$work"
  curl -fLO https://github.com/libsdl-org/SDL/releases/download/release-3.4.22/SDL3-3.4.22.tar.gz
  echo '60311d7eb782ba4db8dcf29c01c25e04071973a464a31dd96016dcdbe3ec9427  SDL3-3.4.22.tar.gz' | sha256sum -c -
  tar -xzf SDL3-3.4.22.tar.gz
  cmake -G Ninja -S SDL3-3.4.22 -B build -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX="$prefix" -DCMAKE_INSTALL_LIBDIR=lib -DSDL_WAYLAND=OFF
  cmake --build build
  cmake --install build
)
export PKG_CONFIG_PATH="$prefix/lib/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
export LD_LIBRARY_PATH="$prefix/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
```

Compare the same scripted workload on a graphical desktop. Linux puts the
second executable in `dist/linux-sdl3gpu/bin/`.

```sh
make run-motionlab BACKEND=sdl2 ARGS="-capture dist/bench-sdl2"
make run-motionlab BACKEND=sdl3gpu ARGS="-capture dist/bench-sdl3gpu"
make run-motionlab BACKEND=sdl3gpu ARGS="-software -capture dist/bench-sdl3software"
```

Compare the two `motion-benchmark.json` reports and their PNGs. The GPU
build should report renderer `gpu` and its device driver.
The `-software` Motion Lab switch explicitly requests SDL's software renderer;
its report should say `software` for both renderer and device. This uses the
same SDL3 build and CPU-transformed geometry, without creating a GPU renderer.
Motion frames cache geometry in a GPU vertex buffer and pass translation,
scale, rotation and opacity to a vertex shader. Scene or layer order changes
rebuild the buffer. The GPU pass draws into a texture for SDL presentation
and capture. SDL2 and explicit software windows retain CPU transforms.
Compare `motion_prepare_median_us` for CPU preparation and
`motion_frame_median_ms` and `motion_frame_p95_ms` for the whole draw
including presentation. These timings exclude PNG capture.

The SDL3 build embeds DXIL and SPIR-V from `internal/platform/shaders`.
After editing `motion.hlsl`, regenerate both formats with Microsoft DirectX
Shader Compiler v1.8.2505.1 using
`./internal/platform/shaders/build.ps1 -Dxc path/to/dxc.exe`. Normal builds
need no shader compiler.

For native pixel and input regression tests, set
`VOA_TEST_RENDERER=sdl3gpu` and run `go test -tags=sdl3gpu -count=1 ./internal/platform`
in the configured build environment. For the baseline set
`VOA_TEST_RENDERER=sdl2` and use `-tags legacysdl`. To exercise SDL3's software
renderer instead, use `VOA_TEST_RENDERER=sdl3software` with the SDL3 tag.

## Motion Lab

Select **12 more motions** in the header to try the wave, ripple, bounce,
shake, crossing paths, elastic fan, dissolve, cascade, easing race, heartbeat,
spotlight and fold animations. Replay individual cards or select **Play all**.
**Basics** returns to the original four demos. Open the gallery directly with
`make run-motionlab ARGS="-gallery"`. Use `-gallery -capture dist/studies`
to capture the gallery and exercise navigation. Plain `-capture` keeps the
original benchmark workload.

Run `make run-motionlab` to drag the thumb, retarget a spring, play the
staggered timeline or reorder the cards. The app thread owns the page,
callbacks and gesture controllers. It publishes the initial tree and subsequent
layout changes through the same serialized scene mailbox as `unified`.

The render thread owns SDL, the atlas and each keyed layer's translation,
scale and opacity tracks. It targets input against the last presented frame
and sends timestamped batches to the app in order. While the app is busy,
existing animations keep advancing. New gestures need an app response.
The live loop uses the display refresh rate when available, falls back to a
120 Hz budget and waits for input when idle.

Run `make run-motionlab ARGS="-capture dist/motion-check"` to exercise the
same threads with a deterministic 120 Hz clock. The capture writes frames and
`motion-benchmark.json` with thread IDs, scene revisions, retained layer count,
atlas uploads and draw timings. Draw timings exclude input and queue latency.

## Composing demos

Start with [the kitchen page](demo/pages/kitchen.go) or [the behavior lab](demo/pages/behavior.go).
Each component is a Go function. Commands supply flags and capture scripts. The app runtime owns the window for program-based demos.

- [Atoms](demo/atoms) apply shared text styles to Voa primitives.
- [Molecules](demo/molecules) combine primitives into headings, rows and cards.
- [Organisms](demo/organisms) build interactive panels and expose typed handles for fixtures.
- [Templates](demo/templates) arrange panels and register their controls in visual order.
- [Pages](demo/pages) connect state and callbacks to a complete view.

To add a gallery panel, build it in `demo/organisms`, use `p.add(control)` where each
control appears in the row, then place its `Panel` in the page's gallery. Keep popup
and dialog controls in their own overlay scopes.

## License

Voa’s original code is available under the [MIT License](LICENSE). Copyright (c) 2026 Maxiviper117.

Icons, fonts and third-party libraries retain their own licenses. See [Third-party notices](THIRD_PARTY_NOTICES.md) for icon attribution and binary redistribution requirements.

The optional [Blend2D CPU prototype](docs/cpu-renderer.md) uses the SDL3
software window and is selected explicitly at runtime. It has separate native
dependencies, build instructions, and documented correctness limitations.


### Native window host (default)

Voa can run its own CPU renderer and native framebuffer presentation with a
Win32, X11, or Wayland window that Voa creates and owns, with no SDL initialization.
Set `VOA_WINDOW_HOST=native` to require native window ownership. On Linux with
`nativewayland` compiled, native/auto mode prefers an advertised Wayland session
and can fall back to X11 if DISPLAY is set. Explicit `wayland` and `x11` require
that host; `x11` is Linux-only. With the `nativevulkan` tag, Auto first selects
qualified native Vulkan on the selected native host and can fall back to its own
CPU renderer without recreating the window; explicit GPU fails if unavailable.
`VOA_WINDOW_HOST=auto` permits SDL fallback only in explicit legacy builds. An untagged or `nativevulkan` build has no SDL fallback. In explicit legacy builds, the SDL host is available and can be selected for comparisons.
See [native window host](docs/native-window-host.md) for coverage and limits.

### Native Vulkan backend (opt-in build)

With Vulkan headers installed, `go build -tags nativevulkan ./cmd/...` enables
the native Win32/XCB Vulkan GPU path. The loader is discovered at runtime.
`VOA_WINDOW_HOST=native` requires the native host (explicit GPU policy never
falls back to CPU). Auto policy can use the native CPU renderer when the GPU
isn't qualified. Existing SDL builds remain available during migration.
See [native Vulkan verification and requirements](internal/platform/vulkan/README.md).


### SDL-free native build and legacy comparison

Build all production executables without SDL headers, linker libraries, or
runtime DLLs:

```sh
go build -tags nativevulkan ./cmd/...
```

Omit `nativevulkan` for an ordinary CPU-only native build (`go build ./cmd/...`). With the Vulkan tag Auto tries
qualified Vulkan hardware and falls back to native CPU (not SDL); an explicit
GPU request never silently falls back. Vulkan is loaded from the installed
graphics runtime on demand. The native build accepts Win32 and XCB hosts; the Linux make distribution also includes native Wayland.
Use `make BACKEND=sdl2`, `windows/build.ps1 -SDL2Legacy` or `BACKEND=sdl3gpu`
only for legacy comparative paths; for direct Go commands use `-tags legacysdl` or `-tags sdl3gpu`. The earlier `nativeonly` tag remains a compatibility alias. Legacy packages are kept in separate
directories and never mixed into the native runtime manifest.

For SDL-only comparison fixtures on Linux, install `libsdl2-dev` separately and select `BACKEND=sdl2`; the native package does not require it.
