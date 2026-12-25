# Android native CPU surface

This is the concrete Android CPU **presentation adapter**, not the complete
Voa Android host. It shares the portable `cpupresent.Presentation` damage
and invalidation logic and `display.Metrics` DIP conversions with Win32/XCB
and Wayland. Its source pixels are Voa's existing ownraster opaque ARGB
canvas, never an Android Canvas, WebView or substitute UI painter.

## Native owner contract

- The lifecycle callback lane assigns a strictly increasing epoch to each
  created/changed surface, even at identical dimensions. `FromSurface`
  uses the real `ANativeWindow_fromSurface` to acquire a reference from the
  current JNI thread; `RetainWindow` acquires a borrowed NativeActivity
  window. `Owner.Attach` consumes one acquired reference, including on
  rejection. It validates geometry/density and retires the old epoch without
  blocking on an old post.
- The render owner reads `Snapshot` for exact physical dimensions and density,
  then uses the shared metrics and renderer to build a frame. A
  `Presenter.Present(epoch, frame, damage)` acquires an independent native
  lease, validates epoch/dimensions, and calls the shared presentation damage
  path. It forces a full redraw after an epoch change, resize, exposure or
  failed/deferred transfer. Idle valid presentation skips native transfer.
  Publish current hit geometry only when `Result.Presented` is true, carrying
  the exact epoch; input must also be checked against that epoch.
- The adapter calls actual NDK `ANativeWindow_lock` and
  `ANativeWindow_unlockAndPost` on the rendering thread, never the UI callback
  thread. Use RGBA_8888 or RGBX_8888 for the native surface. Android may expand
  the requested dirty rectangle as buffers rotate; every returned pixel is
  redrawn, respecting stride and converting AARRGGBB to byte-ordered RGBA with
  opaque alpha. Actual copied pixels are reported. Unexpected native size,
  format or invalid dirty bounds cannot acknowledge a frame; every successful
  lock is balanced by unlock/post.
- Surface replacement can happen while an old post is blocked. The lease
  keeps its reference valid, but the old post may not publish against the
  new epoch. The lifecycle mutex is never held across native lock/post.
  **Android requires the drawing thread to be quiescent before a destruction
  callback returns.** The serialized lifecycle lane uses
  `DetachAndWait(currentEpoch)` (also waits preceding retired resize leases)
  and `Close` for final destruction. New leases are disallowed immediately,
  then existing native calls and reference releases drain without holding
  the mutex. A stale destruction cannot retire a newer epoch. On zero-sized
  surfaces, retire the current epoch; never render against old dimensions.
  Native lock may block; no false claim of nonblocking Android API semantics.

References: [ANativeWindow](https://developer.android.com/ndk/reference/group/a-native-window),
[SurfaceHolder.Callback](https://developer.android.com/reference/android/view/SurfaceHolder.Callback),
[NativeActivity](https://developer.android.com/ndk/samples/sample_na).

## Verification scope

The host fixture exercises damage/epoch/reference lifetime with an injected
blocked post and exact drain, including same-size replacement and stale
destruction. It is not an emulated Android native API. The host C test runs the
identical pixel-conversion function with nontrivial stride and expanded
rectangles. The Android-tagged C/Go implementation is compiled and linked
against the real NDK; the separate NativeActivity canary uses genuine Android
callbacks and adapter rather than a synthetic platform header or mock DLL.

See [device probe](../../../tools/android/README.md). Actual Android device
execution, application/input/font integration, clipboard, native IME and GPU
remain separate gates.
