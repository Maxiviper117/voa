#!/usr/bin/env bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
dir="$(mktemp -d)";trap 'rm -rf -- "$dir"' EXIT
cp "$src/Isolation.tla" "$src"/isolation*.cfg "$dir/"
cd "$dir"
for spec in 'isolation|0|No error has been found.' 'isolation-stale|12|Invariant Monotonic is violated.' 'isolation-witness|12|Invariant NoBusyFrames is violated.' 'isolation-blocked|0|No error has been found.';do
 IFS='|' read -r config expected pattern <<< "$spec"
 status=0;output="$("$tla" -config "$config.cfg" Isolation.tla 2>&1)" || status=$?
 if [[ $status != "$expected" ]] || ! grep -Fq "$pattern" <<< "$output";then printf '%s\n' "$output";exit 1;fi
 printf '%s: %s\n' "$config" "$pattern";grep -E '^[0-9]+ states generated' <<< "$output"
done
