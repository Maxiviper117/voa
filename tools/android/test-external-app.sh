#!/usr/bin/env bash
# Build the shipped external example from a clean Go module, not Voa's module.
set -euo pipefail
repo="$(cd "$(dirname "$0")/../.." && pwd)"
out="${1:?provide output directory}"
mkdir -p "$out"; out="$(realpath "$out")"
module="$(mktemp -d)"
trap 'rm -rf -- "$module"' EXIT
cp "$repo/tools/android/example/"*.go "$module/"
(
 cd "$module"
 go mod init example.com/independent-counter
 go mod edit -require=github.com/Maxiviper117/voa@v0.0.0 -replace="github.com/Maxiviper117/voa=$repo"
 # Run the same independently owned typed program and verify its story model.
 go test -buildvcs=false ./...
 go run github.com/Maxiviper117/voa/cmd/voa-android -id com.example.independentcounter -label 'Counter & Co' -out "$out/counter"
)
bash "$repo/tools/android/build-app-probe.sh" "$out/probe"
"$AAPT2" dump badging "$out/counter/voa-app.apk" > "$out/counter/badging.txt"
"$AAPT2" dump badging "$out/probe/voa-app-probe.apk" > "$out/probe/badging.txt"
grep -Fq "package: name='com.example.independentcounter' versionCode='1'" "$out/counter/badging.txt"
grep -Fq "package: name='io.voa.appprobe'" "$out/probe/badging.txt"
grep -Fq "application: label='Counter & Co'" "$out/counter/badging.txt"
grep -Fq "application: label='Voa native app'" "$out/probe/badging.txt"
for app in "$out/counter" "$out/probe"; do
 grep -Fq "launchable-activity: name='io.voa.appprobe.AppActivity'" "$app/badging.txt"
 grep -Fq "native-code: 'arm64-v8a' 'x86_64'" "$app/badging.txt"
 for abi in arm64-v8a x86_64; do
  readelf="$app/$abi.readelf.txt"
  python3 - "$readelf" <<'PY'
import re,sys
imports = set(re.findall(r'Shared library: \[([^]]+)\]',open(sys.argv[1]).read()))
assert imports == {'libandroid.so','liblog.so','libdl.so','libc.so'}, imports
PY
 done
done
python3 - "$out" <<'PY'
from pathlib import Path
import zipfile,sys
root=Path(sys.argv[1])
with zipfile.ZipFile(root/"counter/voa-app.apk") as app, zipfile.ZipFile(root/"probe/voa-app-probe.apk") as probe:
    assert app.read("classes.dex")==probe.read("classes.dex"), "Java platform adapters differ"
    for abi in ("arm64-v8a","x86_64"):
        path=f"lib/{abi}/libvoa_app_probe.so"
        a,b=app.read(path),probe.read(path)
        assert a!=b and b"Independent Counter" in a and b"Voa / Android" in b
        assert b"Voa / Android" not in a and b"Independent Counter" not in b
PY
sha256sum "$out/counter/voa-app.apk" "$out/probe/voa-app-probe.apk"
