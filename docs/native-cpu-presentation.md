# Native CPU framebuffer presentation

This document describes the original framebuffer dependency-removal slice.
The current default build uses the [native window host](native-window-host.md),
which owns both window and framebuffer without SDL. For the historical
SDL-host comparisons below, explicitly build with `legacysdl` or `sdl3gpu`.
In those builds, `ui.CPU` and the CPU branch of `ui.Auto` still use SDL to create the
window, deliver input, pump lifecycle events, and query logical display units.
The native presentation target owns the physical surface and presents Voa's
opaque ARGB canvas directly. SDL's renderer, framebuffer texture and glyph
texture are not created for that path; Cairo is retained as a 1×1 font context.

## Select a target

- Default (or `VOA_CPU_PRESENT=sdl`): the current SDL software presenter.
- `VOA_CPU_PRESENT=auto`: probe the native surface, fall back to SDL if the
  platform/surface format or shared-memory attachment is unsupported. A
  recoverable presentation error retires the native target, rebuilds the SDL
  resources and repaints the current frame in full.
- `VOA_CPU_PRESENT=native`: require a native surface; report initialization or
  presentation failures, never silently fall back.

```sh
VOA_CPU_PRESENT=auto make run-kitchen BACKEND=sdl2
VOA_CPU_PRESENT=native make run-workspace BACKEND=sdl2
```

PowerShell: `$env:VOA_CPU_PRESENT = 'native'` before launching a CPU app.
Use `ui.CPU` when explicitly comparing presenters. GPU selection is unchanged.
The low-level SDL-only `OpenBackend` remains available for old renderer
fixtures. The paired `OpenRenderer` is used by applications.

## Native targets

- **X11 MIT-SHM:** the SDL-created XID is borrowed on the owner thread. A
  separate XCB connection owns a GC and a private 0600 SysV shared segment.
  Dirty rows are copied into the reusable segment and submitted with checked
  SHM PutImage requests. Explicit MIT-SHM completion events fence successful
  reads before any shared-buffer reuse. The segment is
  marked for deletion after server attach; resize/close detach before release.
  Only verified little-endian 32-bit storage with RGB masks matching the
  opaque framebuffer is accepted. Remote X11, Wayland or unavailable SHM
  falls back in `auto` mode. No SDL texture transfer or full backbuffer copy.
- **Win32 DIB:** use the SDL-created HWND, a top-down 32-bit bitmap and
  `StretchDIBits` for dirty rectangles. Finish with `GdiFlush`; acquire/release
  the window DC within a submit. No extra retained SDL texture.

Linux builds need `libx11-dev libxcb1-dev libxcb-shm0-dev libxcb-randr0-dev libsdl2-dev` in
addition to the existing text stack. SDL3 builds use SDL3 headers instead.
Win32 uses the SDK's SDL headers and system GDI/User32, not extra bundled DLLs.
Native Wayland and Android `ANativeWindow` targets are future host integrations;
Android is not currently an available build target. The CPU surface contract
is intentionally independent of SDL renderer/texture types.

## Correctness and verification

The first frame, extent changes, exposure and failed submits invalidate the
presentation regardless of dirty-raster state. The next successful submit is
full. Otherwise only dirty regions are transferred; empty damage skips work.
Native capture reads the target after presentation, rather than silently
substituting the source canvas. Keep close, resize and all native submits on
the window owner thread. The OS can still clip while resizing; on exposure
repaint the complete current drawable. The API reports submitted bytes, not
compositor copy traffic or scanout timing.

```sh
bash model/verify-cpu-presentation.sh
python tools/acceptance/run.py CPUPresentation
python tools/acceptance/run.py CPUPresentation --negative-control
# Actual desktop tests, with an unobscured local X11 display or Win32 desktop:
python tools/acceptance/run.py CPUDesktop
VOA_NATIVE_CPU_DESKTOP=1 go test ./internal/platform -run '^TestNativeCPUPresentationDesktop$' -v
VOA_NATIVE_CPU_DESKTOP=1 go test ./internal/platform -run '^$' -bench '^BenchmarkNativeCPUTransport$' -benchtime=2s
```

The contract page runs the real Voa rasterizer through a deterministic memory
presentation target and validates full/edit/expose/resize transfers, idle
skipping, exact readback and absence of SDL renderer/textures. It does not
claim X11 or Win32 device acceptance. The Desktop page requires the real
native target and fails on unsupported platforms. The native transports
remain opt-in until physical desktop and timing evidence is available.
