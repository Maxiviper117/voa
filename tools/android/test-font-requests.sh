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
