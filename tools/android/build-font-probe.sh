#!/usr/bin/env bash
# Build the genuine API31+ Android native font-mask and SurfaceView probe.
set -euo pipefail
cd "$(dirname "$0")/../.."
: "${ANDROID_NDK_HOME:?Set ANDROID_NDK_HOME}"
: "${ANDROID_JAR:?Set ANDROID_JAR}"
: "${AAPT2:?Set AAPT2}"
: "${ZIPALIGN:?Set ZIPALIGN}"
: "${APKSIGNER_JAR:?Set APKSIGNER_JAR}"
: "${D8_JAR:?Set D8_JAR}"
out="${1:-$PWD/artifacts/android-font-probe}"
mkdir -p "$out"; out="$(realpath "$out")"
toolchain="${ANDROID_NDK_TOOLCHAIN:-$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64}"
classes="$(mktemp -d "$out/classes.XXXXXX")"
dex="$(mktemp -d "$out/dex.XXXXXX")"
trap 'rm -rf -- "$classes" "$dex"' EXIT
java -m jdk.compiler/com.sun.tools.javac.Main -source 8 -target 8 -classpath "$ANDROID_JAR" \
  -d "$classes" tools/android/fontprobe/java/io/voa/fontprobe/*.java
mapfile -d '' -t classfiles < <(find "$classes" -name '*.class' -print0)
java -cp "$D8_JAR" com.android.tools.r8.D8 --lib "$ANDROID_JAR" --min-api 31 --output "$dex" "${classfiles[@]}"
for target in 'arm64:arm64-v8a:aarch64-linux-android31' 'amd64:x86_64:x86_64-linux-android31'; do
 IFS=: read -r arch abi prefix <<< "$target"
 mkdir -p "$out/lib/$abi"
 so="$out/lib/$abi/libvoa_font_probe.so"
 GOOS=android GOARCH="$arch" CGO_ENABLED=1 CC="$toolchain/bin/$prefix-clang" \
    go build -trimpath -buildmode=c-shared -ldflags='-s -w' -o "$so" ./tools/android/fontprobe
 "$toolchain/bin/llvm-readelf" -h -d -lW "$so" > "$out/$abi.readelf.txt"
 "$toolchain/bin/llvm-nm" -D "$so" > "$out/$abi.symbols.txt"
 grep -q ' T Java_io_voa_fontprobe_ProbeActivity_draw$' "$out/$abi.symbols.txt"
 grep -q 'U ANativeWindow_fromSurface$' "$out/$abi.symbols.txt"
 if grep -Ei 'NEEDED.*(SDL|cairo|pango|rsvg)' "$out/$abi.readelf.txt"; then exit 1; fi
 python3 - "$out/$abi.readelf.txt" <<'PY'
import sys
loads=[line.split() for line in open(sys.argv[1]) if line.strip().startswith("LOAD ")]
assert loads and all(int(row[-1],16)>=0x4000 for row in loads)
PY
done
"$AAPT2" link -I "$ANDROID_JAR" --manifest tools/android/fontprobe/AndroidManifest.xml -o "$out/base.apk"
python3 - "$out" "$dex" <<'PY'
from pathlib import Path
import zipfile,sys
root=Path(sys.argv[1])
with zipfile.ZipFile(root/"base.apk","a",compression=zipfile.ZIP_STORED) as apk:
    apk.write(Path(sys.argv[2])/"classes.dex","classes.dex")
    for library in sorted((root/"lib").glob("*/libvoa_font_probe.so")):
        apk.write(library,library.relative_to(root))
PY
"$ZIPALIGN" -P 16 -f 4 "$out/base.apk" "$out/aligned.apk"
if [[ ! -f "$out/font-probe-debug.jks" ]]; then
 keytool -genkeypair -storetype PKCS12 -keystore "$out/font-probe-debug.jks" -storepass android \
   -alias font-probe-debug -keyalg RSA -keysize 2048 -validity 365 -dname 'CN=Voa Font Probe Debug' >/dev/null
fi
java -jar "$APKSIGNER_JAR" sign --v2-signing-enabled true --v3-signing-enabled true --ks "$out/font-probe-debug.jks" --ks-pass pass:android \
  --ks-key-alias font-probe-debug --key-pass pass:android --out "$out/voa-font-probe.apk" "$out/aligned.apk"
"$ZIPALIGN" -c -P 16 4 "$out/voa-font-probe.apk"
java -jar "$APKSIGNER_JAR" verify --verbose "$out/voa-font-probe.apk"
"$AAPT2" dump badging "$out/voa-font-probe.apk"
