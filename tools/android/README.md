# Android CPU surface NativeActivity acceptance canary

This is a **device probe**, not a finished Voa Android app. It uses the
production `androidsurface.Owner` and `Presenter`, actual Android
`NativeActivity` surface callbacks and the existing Voa ownraster painter
for a colored, rounded geometry/stride canary. It paints a full frame and
then requests a tiny partial damage transfer; Android may require a larger
area because of buffer rotation. Android's redraw and destroy callbacks
honor frame completion and the lease drain barrier. Rendering runs in a
separate locked Go OS thread.

On a Linux build host with a genuine Android NDK installed:

```sh
export ANDROID_NDK_HOME=/path/to/android-ndk
bash tools/android/build-surface-probe.sh
```

This cross-links actual arm64-v8a and x86_64 API-26 shared libraries,
auditing NativeActivity/ANativeWindow symbols, native shared library
dependencies and 16 KiB ELF LOAD alignment (no SDL). Set
`ANDROID_NDK_TOOLCHAIN` if using an extracted official compiler/sysroot
with a different directory layout.

Optionally set `ANDROID_JAR` (API 35), `AAPT2`, `ZIPALIGN` and
`APKSIGNER_JAR` to installed Android build tooling. The script then
packages a pure NativeActivity APK (no Java source/Dex), stores native
libraries uncompressed with 16 KiB ZIP alignment, creates a throwaway local
debug keystore if needed, signs the debug probe and verifies signature,
alignment, package name and both ABIs. Do not use this debug key for any
production purpose. Generated output belongs in the ignored artifacts
directory (or an explicit scratch output directory).

When a device or emulator is authorized and available:

```sh
adb install -r artifacts/android-surface-probe/voa-surface-probe.apk
adb shell am start -n org.voa.surfaceprobe/android.app.NativeActivity
adb logcat -s VoaSurfaceProbe
```

Inspect the red/green/blue rounded surfaces, yellow patch and bottom stripe.
On rotation or surface re-creation, check new epoch / full damage, then
partial/expanded transfer pixels in logcat. Background and restore; verify
no stale-post errors or native crashes. This is a gate for physical/emulated
Android acceptance; a cross-compiled APK is not evidence of device execution.

Toolchain provenance for the verified cloud compile: public AOSP NDK r30
30.0.16248370 (commit
[92537cd408ece74f1a3d0fe608932c14221e796e](https://android.googlesource.com/toolchain/prebuilts/ndk/r30/+/92537cd408ece74f1a3d0fe608932c14221e796e),
official Android Clang 21.0.0 and sysroot). Public AOSP platform SDK prebuilts
commit [3af7c93524be6f51e092b87b17f009f13ee98b43](https://android.googlesource.com/platform/prebuilts/sdk/+/3af7c93524be6f51e092b87b17f009f13ee98b43),
API 35 android.jar, aapt2/zipalign/apksigner. Tool binaries are not vendored
in Voa. The normal platform build can use installed NDK/SDK under their
applicable terms.

Host-only pixel conversion:
```sh
bash tools/android/test-pixels.sh
```
