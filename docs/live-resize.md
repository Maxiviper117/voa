# Live native window resize

On Windows the OS-owned move/size modal loop can block SDL's event pump
until the title bar or resize border is released. SDL 2.32.10 and 3.4.22
send expose events from within that loop, so setting a redraw flag alone
does not repaint the actual resized client area. See
[SDL's live-resize guidance](https://wiki.libsdl.org/SDL3/AppFreezeDuringDrag).

The application now registers a render-only frame callback with the SDL
window watcher. It is armed only around event pumping, runs on the SDL
owner thread, rejects nested dispatch and uses the same pacing, scene
mailbox, layout and motion clock as the ordinary frame path. The callback
does not pump SDL events, consume ordered input, or invoke an app reducer.
Errors are retained and returned to the caller when the pump resumes.

Same-scale window resizes keep shaped text, font generation, immutable CPU
glyph masks, GPU atlas, and GPU pipeline resources. A fresh physical
framebuffer (and GPU render target where applicable) is allocated and the
retained scene is laid out for the new viewport. A change in DPI/font
generation or device loss still uses the complete resource-recovery path.

## Verify

- `SDL_VIDEODRIVER=dummy VOA_ACTOR_NATIVE=cpu go test -tags legacysdl ./internal/platform ./app -run 'TestLive(Expose|Resize)' -v`: native synchronous expose and 20 consecutive sizes while the ordinary render loop is withheld, verify retained fonts and advancing motion.
- `VOA_WINDOWS_MODAL=cpu go test ./app -run '^TestWindowsLiveResizeModal$' -v`: interactive Windows desktop only. Enters Win32's SC_SIZE modal loop with asynchronously posted sizes targeted to a uniquely named test window; checks actual callback frames before the normal loop resumes. Repeat with `VOA_WINDOWS_MODAL=gpu` and `-tags=sdl3gpu` on hardware.
- On a physical desktop drag a resize border for several seconds with motion running. Confirm updated layout, clipping, footer and scrollbar positions before releasing the mouse. Check move/resize completion, close, minimize and DPI transitions as well.

The OS can still throttle native modal timer callbacks, so a physical
drag's frame cadence is not guaranteed merely because the Linux fixtures pass.
