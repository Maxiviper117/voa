# Voa

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Voa is an experimental native Go UI framework. Windows amd64 and Linux share the SDL2 event loop and renderer, Cairo/FreeType glyph atlas, HarfBuzz shaping, SVG masks, signals, behavior controllers and motion code.

## Build and run demos with Make

Install GNU Make and the native prerequisites for [Windows](#windows-amd64)
or [Linux](#linux). Run these commands from the repository root.

```sh
make help                          # Show the detected OS and available demos
make build                         # Build all demos
make build-studio                  # Build just Studio
make run                           # Build and launch the kitchen sink
make run-behaviorlab               # Build and launch the behavior lab
make run-typebench ARGS="-projects"
make run DEMO=kitchen ARGS="-capture dist/kitchen-check"
```

Use `build-<name>` or `run-<name>` with any name from `make help`.
Make reads `go env GOHOSTOS`. Linux builds go to `dist/linux/bin/`.
On Windows, Make calls [the PowerShell build](windows/build.ps1) to put
the selected executables and their DLLs in `dist/windows/bin/`. For a custom
MSYS2 location, use `make build MSYS2=D:/msys64`. The PowerShell environment
changes stay inside Make's child process.

## Windows amd64

Install Windows Go 1.27+ and [MSYS2](https://www.msys2.org/) at C:\msys64. In an MSYS2 UCRT64 terminal, install the native compiler, CMake and Ninja.

```sh
pacman -Syu
# If prompted, reopen UCRT64 and repeat pacman -Syu.
pacman -S --needed mingw-w64-ucrt-x86_64-{gcc,cmake,ninja}
```

From the repository root in PowerShell, run the following. Close each window to continue to the next command.

```powershell
.\windows\build.ps1
.\dist\windows\bin\kitchen.exe
.\dist\windows\bin\behaviorlab.exe
.\dist\windows\bin\unified.exe
```

For another MSYS2 location use `.\windows\build.ps1 -MSYS2 D:\msys64`. The script sets the current shell's PATH, CC, GOOS, GOARCH, CGO_ENABLED and cgo include and linker flags. It runs `go build -trimpath -o dist/windows/bin/ ./cmd/kitchen ./cmd/behaviorlab ./cmd/unified`. The tested toolchain was Go 1.27.4 and UCRT64 GCC 15.2.0. No WSL or MSYS runtime is needed to launch these executables.

### Dependencies and deployment

The build checks the local pacman cache first and downloads missing UCRT64 archives from repo.msys2.org. [packages.sha256](windows/packages.sha256) pins the graphics packages and their dependencies. Keep the archives in `dist/windows-deps` for offline builds if the upstream versions become unavailable. Go, GCC, CMake (3.20+) and Ninja are separate build prerequisites.

The build compiles [libtiff 4.7.1](https://download.osgeo.org/libtiff/tiff-4.7.1.tar.gz) from pinned source with JBIG disabled. JBIG-compressed TIFFs are unsupported in this Windows bundle. The other TIFF codecs remain enabled. The script checks the required codecs and rejects JBIG imports across the packaged executables and DLLs.

For local testing, copy **the entire dist/windows directory**. Before sharing binaries, review the [Windows redistribution requirements](THIRD_PARTY_NOTICES.md#redistributing-binaries). Keep these paths together.

- `bin/` contains the executables and all 43 required non-system DLLs. [runtime.csv](windows/runtime.csv) pins the prebuilt DLLs and identifies the source archive for libtiff. Its DLL hash is blank until compilation.
- `runtime.csv` in the distribution records the actual SHA-256 of every DLL, including the locally compiled libtiff. Direct imports include SDL2.dll, libcairo-2.dll, libharfbuzz-0.dll, librsvg-2-2.dll, libgobject-2.0-0.dll and libfontconfig-1.dll.
- `LICENSE` and `THIRD_PARTY_NOTICES.txt` contain Voa’s MIT license and the notices generated for this build.
- `etc/fonts/fonts.conf` lets Fontconfig locate Windows fonts. The atlas uses Segoe UI and Consolas through FreeType. SDL chooses the accelerated driver, tested with Direct3D.

### Verification

Run in the same PowerShell session after the build. Captures open real windows and inject SDL events, so use an interactive desktop. The unified fixture checks thread separation, stale input, resize and animation during an application stall.

```powershell
go test ./...
go test -race ./...
go vet ./...
.\dist\windows\bin\kitchen.exe -capture "$env:TEMP\voa-kitchen"
.\dist\windows\bin\behaviorlab.exe -capture "$env:TEMP\voa-behaviorlab"
.\dist\windows\bin\unified.exe -capture "$env:TEMP\voa-unified"
```

## Linux

On Ubuntu or Debian with Go 1.27+ and cgo enabled, run the following.

```sh
sudo apt install build-essential libsdl2-dev libcairo2-dev libharfbuzz-dev librsvg2-dev libglib2.0-dev
go run ./cmd/kitchen
go run ./cmd/behaviorlab
SDL_VIDEODRIVER=offscreen go run ./cmd/kitchen -capture /tmp/voa-kitchen
```

See the [component gallery](README-kitchen.md) and [behavior lab](README-behaviors.md) for details.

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
depends on scene and platform, never on `ui`. `unified` retains its public
entry points.

`internal/platform` owns SDL, Cairo, HarfBuzz and cgo handles and the locked OS
thread. `ui` exposes aliases and thin adapters for the existing window and
atlas APIs. Windows and Linux use the same implementation and build tags. Icon
assets and their third-party notices are in `internal/icons/assets`; copies of
the notices also remain at their former `ui/icons` location.

The legacy `Window.BoardEvent` and `Window.InjectBoard` methods accept a small
board interface rather than a concrete `*ui.Board` so platform code does not
import `ui`. Existing direct calls continue to work; code that assigns either
method to a function value with an exact `*ui.Board` parameter must adapt it.

## Motion Lab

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
Each component is a Go function. The commands in `cmd/` own window setup, flags and capture scripts.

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
