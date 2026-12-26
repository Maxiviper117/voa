"""Run a pinned AgNesse page against a fresh native Go capture."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
from urllib.request import urlopen

ROOT = Path(__file__).resolve().parents[2]
CACHE = ROOT / "artifacts/agnesse"
PAGES = {
    "AndroidColorGlyph": ("internal/platform/androidfont", "TestAndroidColorGlyphContract", "VOA_ANDROID_COLOR_GLYPH_REPORT", 13, []),
    "AndroidFontRecovery": ("android", "TestAndroidFontRecoveryContract", "VOA_ANDROID_FONT_RECOVERY_REPORT", 24, []),
    "AndroidBundledFonts": ("android", "TestAndroidBundledFontContract", "VOA_ANDROID_BUNDLED_FONT_REPORT", 12, []),
    "AndroidFontStyle": ("internal/platform/androidfont", "TestAndroidFontStyleContract", "VOA_ANDROID_FONT_STYLE_REPORT", 19, []),
    "AndroidOutputLock": ("cmd/voa-android", "TestOutputLockContract", "VOA_ANDROID_LOCK_REPORT", 8, []),
    "AndroidRegistration": ("android", "TestRegistrationContract", "VOA_ANDROID_REGISTER_REPORT", 10, []),
    "AndroidAccessibility": ("internal/platform/androidhost", "TestAndroidAccessibilityContract", "VOA_ANDROID_ACCESS_REPORT", 23, []),
    "AndroidAccessibilityApp": ("internal/platform/androidhost", "TestAndroidAccessibilityProgram", "VOA_ANDROID_ACCESS_APP_REPORT", 26, []),
    "AndroidAccessibilitySelect": ("internal/platform/androidhost", "TestAndroidAccessibilitySelectProgram", "VOA_ANDROID_ACCESS_SELECT_REPORT", 16, []),

    "PortableIcons": ("internal/platform", "TestPortableIconParity", "VOA_ICON_PARITY_REPORT", 3, []),
    "AndroidDeadKey": ("internal/platform/androidhost", "TestAndroidDeadKeyContract", "VOA_ANDROID_DEAD_REPORT", 21, []),
    "AndroidLimitedIME": ("internal/platform/androidhost", "TestAndroidLimitedIMEContract", "VOA_ANDROID_LIMITED_REPORT", 26, []),
    "AndroidKeyboard": ("internal/platform/androidhost", "TestAndroidKeyboardContract", "VOA_ANDROID_KEYBOARD_REPORT", 17, []),
    "AndroidClipboard": ("internal/platform/androidhost", "TestAndroidClipboardContract", "VOA_ANDROID_CLIPBOARD_REPORT", 7, []),
    "AndroidIME": ("internal/platform/androidhost", "TestAndroidIMEContract", "VOA_ANDROID_IME_REPORT", 25, []),
    "AndroidAppTouch": ("internal/platform/androidhost", "TestAndroidAppProgramTouch", "VOA_ANDROID_APP_TOUCH_REPORT", 15, []),
    "AndroidAppHost": ("internal/platform/androidhost", "TestAndroidHostContract", "VOA_ANDROID_APP_HOST_REPORT", 26, []),
    "HostedProgram": ("app", "TestHostedProgramNativeReceipt", "VOA_HOSTED_PROGRAM_REPORT", 7, []),
    "PortableCPUScene": ("internal/platform", "TestPortableCPUSceneParity", "VOA_CPU_SCENE_REPORT", 5, []),
    "GeometryABI": ("internal/platform", "TestPortableGeometryABI", "VOA_GEOMETRY_ABI_REPORT", 4, []),
    "AndroidFont": ("internal/platform/androidfont", "TestAndroidFontContract", "VOA_ANDROID_FONT_REPORT", 21, []),
    "AndroidSurface": ("internal/platform/androidsurface", "TestAndroidSurfaceContract", "VOA_ANDROID_SURFACE_REPORT", 18, []),
    "IMEOwner": ("internal/platform/imeowner", "TestIMEOwnerContract", "VOA_IME_SHADOW_REPORT", 21, []),
    "IMERanges": ("ui", "TestIMERangeContract", "VOA_IME_RANGE_REPORT", 15, []),
    "PortableIME": ("internal/scene", "TestPortableIMEContract", "VOA_PORTABLE_IME_REPORT", 13, []),
    "NativeHostPreference": ("internal/platform", "TestWaylandPreferenceContract", "VOA_HOST_PREFERENCE_REPORT", 12, []),
    "WaylandDecoration": ("internal/platform/wayland", "TestWaylandDecorationContract", "VOA_WAYLAND_DECOR_REPORT", 25, ["-tags=nativewayland"]),
    "WaylandIME": ("internal/platform/wayland", "TestWaylandIMEContract", "VOA_WAYLAND_IME_REPORT", 25, ["-tags=nativewayland"]),
    "IMEComposition": ("internal/render", "TestIMECompositionRenderContract", "VOA_IME_COMPOSITION_REPORT", 10, []),
    "WaylandGPUGeometry": ("internal/platform/wayland", "TestWaylandGPUGeometryContract", "VOA_WAYLAND_GPU_REPORT", 11, ["-tags=nativewayland,nativevulkan"]),
    "WaylandDrop": ("internal/platform/wayland", "TestWaylandDropContract", "VOA_WAYLAND_DROP_REPORT", 18, ["-tags=nativewayland"]),
    "WaylandClipboard": ("internal/platform/wayland", "TestWaylandClipboardContract", "VOA_WAYLAND_CLIPBOARD_REPORT", 16, ["-tags=nativewayland"]),
    "WaylandSeat": ("internal/platform/wayland", "TestWaylandSeatContract", "VOA_WAYLAND_SEAT_REPORT", 17, ["-tags=nativewayland"]),
    "WaylandBuffers": ("internal/platform/wayland", "TestWaylandBufferContract", "VOA_WAYLAND_REPORT", 16, ["-tags=nativewayland"]),
    "CPUDeferred": ("internal/platform", "TestCPUDeferredContract", "VOA_CPU_DEFERRED_REPORT", 10, []),
    "NativeVulkanRetained": ("internal/platform/vulkan", "TestHeadlessSlotCatchupAndRetainedGeometry", "VOA_VULKAN_RETAINED_REPORT", 6, ["-tags=nativevulkan"]),
    "NativeVulkanWSI": ("internal/platform/vulkan", "TestHeadlessGPU", "VOA_VULKAN_REPORT", 10, ["-tags=nativevulkan"]),
    "Borders": ("demo/pages", "TestNativeBorders", "VOA_BORDER_DIR", 24, ["-tags=sdl3gpu,blend2d"]),
    "CPUPresentation": ("internal/platform", "TestCPUPresentationContract", "VOA_CPU_PRESENT_REPORT", 7, []),
    "NativeIME": ("internal/platform", "TestNativeIMEContract", "VOA_IME_REPORT", 8, []),
    "NativeDrop": ("internal/platform", "TestNativeDropContract", "VOA_DROP_REPORT", 8, []),
    "NativeClipboard": ("internal/platform", "TestNativeClipboardContract", "VOA_CLIPBOARD_REPORT", 8, []),
    "NativePointer": ("internal/platform", "TestNativePointerContract", "VOA_POINTER_REPORT", 8, []),
    "NativeKeyboard": ("internal/platform", "TestNativeKeyboardContract", "VOA_KEYBOARD_REPORT", 11, []),
    "WindowHost": ("internal/platform", "TestWindowHostContract", "VOA_HOST_REPORT", 11, []),
    "CPUDesktop": ("internal/platform", "TestNativeCPUPresentationDesktop", "VOA_CPU_PRESENT_REPORT", 7, []),
}


def pinned(name, url, digest):
    path = CACHE / name
    if not path.exists():
        with urlopen(url, timeout=60) as response:
            data = response.read()
        if hashlib.sha256(data).hexdigest() != digest:
            raise ValueError(f"Download mismatch: {name}")
        path.write_bytes(data)
    if hashlib.sha256(path.read_bytes()).hexdigest() != digest:
        raise ValueError(f"Cache mismatch: {name}")
    return path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("page", choices=PAGES)
    parser.add_argument("--native-only", action="store_true", help="Build the acceptance fixture without SDL")
    parser.add_argument("--negative-control", action="store_true",
                        help="Require one genuine wrong answer on the first measured value")
    args = parser.parse_args()
    package, test, variable, checks, tags = PAGES[args.page]
    if args.native_only:
        if any("sdl3gpu" in tag or "blend2d" in tag for tag in tags):
            parser.error("this comparative fixture requires a legacy backend")
        tags = ["-tags=nativewayland,nativevulkan"] if args.page in ("WaylandBuffers","WaylandSeat","WaylandClipboard","WaylandDrop","WaylandGPUGeometry","WaylandIME","WaylandDecoration") else ["-tags=nativevulkan"]
    CACHE.mkdir(parents=True, exist_ok=True)
    jar = pinned("agnesse-20261120-standalone.jar",
                 "https://github.com/unclebob/agnesse/releases/download/20261120/agnesse-20261120-standalone.jar",
                 "4bd31a6b27a9eb864aa7875ee18db4c4742dc38d470d49a158fcd0879c1c1529")
    pinned("slim.py",
           "https://raw.githubusercontent.com/unclebob/agnesse/26854c97c2a4f9b92915052eefc0ec64ac351399/slim/python/slim.py",
           "8134c0bc68c6f44a24494b39720dcce3860bfaf2a143cffbf49f179a387769a9")
    out = Path(tempfile.mkdtemp(prefix=args.page, dir=CACHE))
    env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
    env[variable] = str(out)
    if args.page in ("NativeVulkanWSI", "NativeVulkanRetained"):
        env["VOA_VULKAN_HEADLESS"] = "1"
    if args.page == "CPUDesktop":
        env["VOA_NATIVE_CPU_DESKTOP"] = "1"
    print(out, flush=True)
    subprocess.run(["go", "test", *tags, "-count=1", "-run",
                    "^" + test + "$", "./" + package], cwd=ROOT, env=env, check=True)
    result = out / "results.json"
    specs = out / "Specs"
    specs.mkdir()
    page = args.page + ".md"
    source = (ROOT / package / "Specs" / page).read_text(encoding="utf-8")
    if args.negative_control:
        old, new = ("| native | 3 |", "| native | 4 |") if args.page == "HostedProgram" else ("| native | 35 |", "| native | 36 |") if args.page == "PortableIcons" else ("| native | 12 |", "| native | 13 |") if args.page == "PortableCPUScene" else ("| native | 2 |", "| native | 3 |") if args.page == "WaylandDrop" else ("| native | 1 |", "| native | 2 |") if args.page in ("WaylandClipboard","WaylandGPUGeometry","IMEComposition","WaylandIME","WaylandDecoration","NativeHostPreference","PortableIME","IMERanges","IMEOwner","AndroidSurface","AndroidFont","GeometryABI","AndroidAppHost","AndroidAppTouch","AndroidIME","AndroidClipboard","AndroidKeyboard","AndroidLimitedIME","AndroidDeadKey","AndroidAccessibility","AndroidAccessibilityApp","AndroidAccessibilitySelect","AndroidRegistration","AndroidOutputLock","AndroidFontStyle","AndroidBundledFonts","AndroidFontRecovery","AndroidColorGlyph") else ("| native | 6 |", "| native | 7 |") if args.page == "WaylandSeat" else ("| native | 4800 |", "| native | 4799 |") if args.page == "WaylandBuffers" else ("| native | 4 |", "| native | 5 |") if args.page == "NativeVulkanRetained" else ("| native | 202 |", "| native | 203 |") if args.page == "NativeVulkanWSI" else ("<=0.04", "<=0.001") if args.page == "Borders" else ("| 20 |", "| 21 |") if args.page == "WindowHost" else ("| native | 1 |", "| native | 2 |") if args.page in ("NativePointer", "NativeClipboard") else ("| native | 0 |", "| native | 1 |") if args.page in ("NativeDrop", "NativeIME") else ("| ação |", "| acao |") if args.page == "NativeKeyboard" else ("480000", "479999")
        source = source.replace(old, new, 1)
    (specs / page).write_text(source, encoding="utf-8")
    run = subprocess.run(["java", "-jar", str(jar), "-r", str(specs.relative_to(ROOT)), "-c",
                          args.page + "?test", "-b", str(result)], cwd=ROOT, env=env)
    report, = json.loads(result.read_text(encoding="utf-8"))["run"]["pages"]
    counts = report["counts"]
    print(counts)
    wrong = int(args.negative_control)
    cell_errors = [cell["error"] for block in report["blocks"] for row in block.get("rows", [])
                   for cell in row["cells"] if cell.get("error")]
    if (report["path"] != args.page or counts["wrong"] != wrong
            or counts["right"] != checks - wrong or counts["ignored"]
            or counts["exceptions"] or counts["tableFailures"] or cell_errors
            or run.returncode != wrong):
        raise SystemExit("Unexpected acceptance results")
    if args.negative_control:
        failures = [(cell["row"], cell["column"], cell["expected"])
                    for block in report["blocks"] for row in block["rows"]
                    for cell in row["cells"] if cell["status"] == "fail"]
        expected = [(3, 2, "4")] if args.page == "HostedProgram" else [(3, 2, "36")] if args.page == "PortableIcons" else [(3, 2, "13")] if args.page == "PortableCPUScene" else [(3, 2, "3")] if args.page == "WaylandDrop" else [(3, 2, "2")] if args.page in ("WaylandClipboard","WaylandGPUGeometry","IMEComposition","WaylandIME","WaylandDecoration","NativeHostPreference","PortableIME","IMERanges","IMEOwner","AndroidSurface","AndroidFont","GeometryABI","AndroidAppHost","AndroidAppTouch","AndroidIME","AndroidClipboard","AndroidKeyboard","AndroidLimitedIME","AndroidDeadKey","AndroidAccessibility","AndroidAccessibilityApp","AndroidAccessibilitySelect","AndroidRegistration","AndroidOutputLock","AndroidFontStyle","AndroidBundledFonts","AndroidFontRecovery","AndroidColorGlyph") else [(3, 2, "7")] if args.page == "WaylandSeat" else [(3, 2, "4799")] if args.page == "WaylandBuffers" else [(3, 2, "5")] if args.page == "NativeVulkanRetained" else [(3, 2, "203")] if args.page == "NativeVulkanWSI" else [(3, 3, "<=0.001")] if args.page == "Borders" else [(3, 2, "21")] if args.page == "WindowHost" else [(3, 2, "2")] if args.page in ("NativePointer", "NativeClipboard") else [(3, 2, "1")] if args.page in ("NativeDrop", "NativeIME") else [(3, 2, "acao")] if args.page == "NativeKeyboard" else [(3, 2, "479999")]
        if failures != expected:
            raise SystemExit(f"Unexpected negative control failures: {failures}")


if __name__ == "__main__":
    main()
