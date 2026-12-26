#!/usr/bin/env bash
# Build a real NativeActivity surface canary, not a full Voa Android app.
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$root"
: "${ANDROID_NDK_HOME:?Set ANDROID_NDK_HOME to an installed Android NDK}"
out="${1:-$root/artifacts/android-surface-probe}"
mkdir -p "$out"
out="$(realpath "$out")"
source tools/android/output-lock.sh
voa_lock_output "$out"
toolchain="${ANDROID_NDK_TOOLCHAIN:-$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64}"
if [[ ! -x "$toolchain/bin/aarch64-linux-android26-clang" ]]; then
    echo 'Android NDK compiler not found' >&2; exit 1
fi
for target in 'arm64:arm64-v8a:aarch64-linux-android26' 'amd64:x86_64:x86_64-linux-android26'; do
    IFS=: read -r arch abi prefix <<< "$target"
    mkdir -p "$out/lib/$abi"
    GOOS=android GOARCH="$arch" CGO_ENABLED=1 CC="$toolchain/bin/$prefix-clang" \
      go build -trimpath -buildmode=c-shared -ldflags='-s -w' -o "$out/lib/$abi/libvoa_surface_probe.so" ./tools/android/surfaceprobe
    # Validate the genuine Android library/entry point, system imports and
    # 16 KiB LOAD segment alignment. No SDL or desktop text libs in this probe.
    so="$out/lib/$abi/libvoa_surface_probe.so"
    "$toolchain/bin/llvm-readelf" -h -d -lW "$so" > "$out/$abi.readelf.txt"
    "$toolchain/bin/llvm-nm" -D "$so" > "$out/$abi.symbols.txt"
    grep -q ' T ANativeActivity_onCreate$' "$out/$abi.symbols.txt"
    grep -q 'U ANativeWindow_lock$' "$out/$abi.symbols.txt"
    grep -q 'U ANativeWindow_unlockAndPost$' "$out/$abi.symbols.txt"
    if grep -Ei 'NEEDED.*(SDL|cairo|pango|rsvg)' "$out/$abi.readelf.txt"; then exit 1; fi
    python3 - "$out/$abi.readelf.txt" <<'PY'
import sys
loads=[line.split() for line in open(sys.argv[1]) if line.strip().startswith("LOAD ")]
assert loads and all(int(row[-1],16)>=0x4000 for row in loads), "ELF LOAD alignment below 16 KiB"
PY
done
if [[ -n "${ANDROID_JAR:-}" && -n "${AAPT2:-}" && -n "${ZIPALIGN:-}" && -n "${APKSIGNER_JAR:-}" ]]; then
    stage="$(mktemp -d "$out/sign.XXXXXX")"
    trap 'rm -rf -- "$stage"' EXIT
    # AAPT2 can package this pure NativeActivity probe without a Java compiler.
    # The only signing material here is a disposable LOCAL DEBUG key.
    "$AAPT2" link -I "$ANDROID_JAR" --manifest tools/android/surfaceprobe/AndroidManifest.xml -o "$out/base.apk"
    python3 - "$out" <<'PY'
from pathlib import Path
import sys, zipfile
root=Path(sys.argv[1])
with zipfile.ZipFile(root/"base.apk","a",compression=zipfile.ZIP_STORED) as apk:
    for library in sorted((root/"lib").glob("*/libvoa_surface_probe.so")):
        apk.write(library,library.relative_to(root))
PY
    "$ZIPALIGN" -P 16 -f 4 "$out/base.apk" "$out/aligned.apk"
    if [[ ! -f "$out/surface-probe-debug.jks" ]]; then
        (umask 077; keytool -genkeypair -storetype PKCS12 -keystore "$stage/surface-probe-debug.jks" \
            -storepass android -alias surface-probe-debug -keyalg RSA -keysize 2048 \
            -validity 365 -dname 'CN=Voa Surface Probe Debug' >/dev/null)
        chmod 600 "$stage/surface-probe-debug.jks"
        mv -- "$stage/surface-probe-debug.jks" "$out/surface-probe-debug.jks"
    fi
    java -jar "$APKSIGNER_JAR" sign --ks "$out/surface-probe-debug.jks" --ks-pass pass:android \
      --ks-key-alias surface-probe-debug --key-pass pass:android --out "$stage/voa-surface-probe.apk" "$out/aligned.apk"
    "$ZIPALIGN" -c -P 16 4 "$stage/voa-surface-probe.apk"
    java -jar "$APKSIGNER_JAR" verify --verbose "$stage/voa-surface-probe.apk"
    "$AAPT2" dump badging "$stage/voa-surface-probe.apk"
    mv -f -- "$stage/voa-surface-probe.apk" "$out/voa-surface-probe.apk"
fi
echo "Probe output: $out"
