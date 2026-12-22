# Voa

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Voa is an experimental native Go UI framework. Windows amd64 and Linux share the SDL2 event loop and renderer, Cairo/FreeType glyph atlas, HarfBuzz shaping, SVG masks, signals, behavior controllers and motion code.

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

## License

Voa’s original code is available under the [MIT License](LICENSE). Copyright (c) 2026 Maxiviper117.

Icons, fonts and third-party libraries retain their own licenses. See [Third-party notices](THIRD_PARTY_NOTICES.md) for icon attribution and binary redistribution requirements.
