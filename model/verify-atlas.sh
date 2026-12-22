#!/usr/bin/env bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
dir="$(mktemp -d)"; trap 'rm -rf -- "$dir"' EXIT
cp "$src/Atlas.tla" "$src"/atlas*.cfg "$dir/"
cd "$dir"
for spec in 'atlas|0|No error has been found.' 'atlas-alias|12|Invariant NoAlias is violated.' 'atlas-reupload|12|Invariant UploadOnce is violated.' 'atlas-tint|12|Invariant UploadOnce is violated.'; do
 IFS='|' read -r config expected pattern <<< "$spec"
 status=0; output="$("$tla" -config "$config.cfg" Atlas.tla 2>&1)" || status=$?
 if [[ $status != "$expected" ]] || ! grep -Fq "$pattern" <<< "$output"; then printf '%s\n' "$output"; exit 1; fi
 printf '%s: %s\n' "$config" "$pattern";grep -E '^[0-9]+ states generated' <<< "$output"
done
