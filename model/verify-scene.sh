#!/usr/bin/env bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
dir="$(mktemp -d)";trap 'rm -rf -- "$dir"' EXIT
cp "$src/SceneRuntime.tla" "$src"/scene*.cfg "$dir/"
cd "$dir"
for spec in 'scene|0|No error has been found.' 'scene-slot|12|Invariant IdentitySafety is violated.' 'scene-focus|12|Invariant IdentitySafety is violated.' 'scene-epoch|12|Invariant IdentitySafety is violated.' 'scene-stale-witness|12|Invariant NoStaleAccepted is violated.';do
 IFS='|' read -r config expected pattern <<< "$spec"
 status=0;output="$("$tla" -config "$config.cfg" SceneRuntime.tla 2>&1)" || status=$?
 if [[ $status != "$expected" ]] || ! grep -Fq "$pattern" <<< "$output";then printf '%s\n' "$output";exit 1;fi
 printf '%s: %s\n' "$config" "$pattern";grep -E '^[0-9]+ states generated' <<< "$output"
done
