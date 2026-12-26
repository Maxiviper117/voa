#!/usr/bin/env bash
# Build the shipped external example from a clean Go module, not Voa's module.
set -euo pipefail
repo="$(cd "$(dirname "$0")/../.." && pwd)"
out="${1:?provide output directory}"
mkdir -p "$out"; out="$(realpath "$out")"
module="$(mktemp -d)"
trap 'rm -rf -- "$module"' EXIT
cp "$repo/tools/android/example/"*.go "$module/"
mkdir "$module/fonts"; cp "$repo/tools/android/example/fonts/voa-fixture.ttf" "$module/fonts/"
(
 cd "$module"
 go mod init example.com/independent-counter
 go mod edit -require=github.com/Maxiviper117/voa@v0.0.0 -replace="github.com/Maxiviper117/voa=$repo"
 # Run the same independently owned typed program and verify its story model.
 go test -buildvcs=false ./...
 go run github.com/Maxiviper117/voa/cmd/voa-android -id com.example.independentcounter -label 'Counter & Co' -out "$out/counter"
 # Capture a real published APK and signer, then verify the rejected build
 # cannot touch any of the already-written files in this canonical directory.
 apk="$out/counter/voa-app.apk"
 key="$out/counter/app-debug.jks"
 [[ "$(stat -c '%a' "$key")" == 600 ]]
 digest="$(sha256sum "$apk")"
 signer() {
  java -jar "$APKSIGNER_JAR" verify --print-certs "$apk" | grep -F 'certificate SHA-256 digest:'
 }
 cert="$(signer)"
 [[ -n "$cert" ]]
 key_digest="$(sha256sum "$key")"
 snapshot() {
  find "$out/counter" -type f ! -name '.voa-build.lock' -print0 | sort -z | xargs -0 sha256sum
 }
 prior="$(snapshot)"
 (
  exec 9>>"$out/counter/.voa-build.lock"
  flock -n 9
  # A distinct application ID tries to build into the same path through
  # the public CLI while the output lock is held by another writer.
  if go run github.com/Maxiviper117/voa/cmd/voa-android -id com.example.competingapp -label 'Competing app' -out "$out/counter" 9>&- > "$module/conflict.log" 2>&1; then
   echo "competing application unexpectedly built" >&2; exit 1
  fi
  grep -Fq 'already has an active build' "$module/conflict.log"
  [[ "$(snapshot)" == "$prior" ]]
 )
 echo 'Contested output: public CLI rejected; prior output unchanged'
 # Fail only the final alignment verification, after real native
 # compilation, packaging, signing and private staging. The previous
 # known-good final file must survive this late failure too.
 cat > "$module/late-failure-zipalign" <<'SH'
#!/usr/bin/env bash
if [[ "$1" == -c ]]; then
 echo 'controlled final alignment verification failure' >&2
 exit 81
fi
exec "$VOA_REAL_ZIPALIGN" "$@"
SH
 chmod +x "$module/late-failure-zipalign"
 if VOA_REAL_ZIPALIGN="$ZIPALIGN" ZIPALIGN="$module/late-failure-zipalign" go run github.com/Maxiviper117/voa/cmd/voa-android -id com.example.competingapp -label 'Competing app' -out "$out/counter" > "$module/failure.log" 2>&1; then
  echo "injected packaging failure unexpectedly succeeded" >&2; exit 1
 fi
 grep -Fq 'controlled final alignment verification failure' "$module/failure.log"
 [[ "$(sha256sum "$apk")" == "$digest" && "$(signer)" == "$cert" && "$(sha256sum "$key")" == "$key_digest" ]]
 echo 'Forced packager failure: prior verified APK and signer unchanged'
 go run github.com/Maxiviper117/voa/cmd/voa-android -id com.example.independentcounter -label 'Counter & Co' -out "$out/counter"
 [[ "$(signer)" == "$cert" && "$(sha256sum "$key")" == "$key_digest" ]]
 echo 'Sequential rebuild: debug key and certificate unchanged'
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
python3 - "$out" "$repo" <<'PY'
from pathlib import Path
import zipfile,sys
root=Path(sys.argv[1])
with zipfile.ZipFile(root/"counter/voa-app.apk") as app, zipfile.ZipFile(root/"probe/voa-app-probe.apk") as probe:
    assert app.read("classes.dex")==probe.read("classes.dex"), "Java platform adapters differ"
    for abi in ("arm64-v8a","x86_64"):
        path=f"lib/{abi}/libvoa_app_probe.so"
        a,b=app.read(path),probe.read(path)
        fixture=(Path(sys.argv[2])/"tools/android/example/fonts/voa-fixture.ttf").read_bytes()
        assert fixture in a and fixture not in b
        assert a!=b and b"Independent Counter" in a and b"Voa / Android" in b
        assert b"Voa / Android" not in a and b"Independent Counter" not in b
PY
sha256sum "$out/counter/voa-app.apk" "$out/probe/voa-app-probe.apk"
