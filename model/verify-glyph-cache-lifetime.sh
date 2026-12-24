#!/usr/bin/env bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
dir="$(mktemp -d)"
trap 'rm -rf -- "$dir"' EXIT
cp "$src/GlyphCacheLifetime.tla" "$src"/glyph-cache-lifetime-*.cfg "$dir/"
cd "$dir"
for mode in 0 1 2 3 4; do
  status=0
  output="$("$tla" -config "glyph-cache-lifetime-$mode.cfg" GlyphCacheLifetime.tla 2>&1)" || status=$?
  printf '%s\n' "$output"
  if [[ "$mode" == 0 ]]; then
    if [[ "$status" != 0 ]] || ! grep -Fq 'No error has been found.' <<< "$output"; then exit 1; fi
  else
    if [[ "$status" != 12 ]] || ! grep -Fq 'Invariant Safe is violated.' <<< "$output"; then exit 1; fi
  fi
done
