#!/usr/bin/env bash
# Pure JVM contract test, not an Android OS shaping test.
set -euo pipefail
root="$(cd "$(dirname "$0")" && pwd)/fontprobe"
out="$(mktemp -d)"
trap 'rm -rf -- "$out"' EXIT
java -m jdk.compiler/com.sun.tools.javac.Main -d "$out" \
 "$root/java/io/voa/fontprobe/FontRequest.java" \
 "$root/test/io/voa/fontprobe/FontRequestTest.java"
java -cp "$out" io.voa.fontprobe.FontRequestTest
repo="$(cd "$root/../../.." && pwd)"
(cd "$repo" && VOA_ANDROID_BUNDLED_FONT_REPORT="$out" go test ./android -run '^TestAndroidBundledFontContract$' -count=1)
java -m jdk.compiler/com.sun.tools.javac.Main -d "$out" \
 "$root/java/io/voa/fontprobe/BundledFonts.java" \
 "$root/test/io/voa/fontprobe/BundledFontsTest.java"
java -cp "$out" io.voa.fontprobe.BundledFontsTest "$out/font-wire.bin"
java -m jdk.compiler/com.sun.tools.javac.Main -d "$out" \
 "$root/java/io/voa/fontprobe/ColorGlyph.java" \
 "$root/test/io/voa/fontprobe/ColorGlyphTest.java"
java -cp "$out" io.voa.fontprobe.ColorGlyphTest
