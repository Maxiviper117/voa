#!/usr/bin/env bash
set -euo pipefail
dir="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
cp "$dir/Signals.tla" "$dir"/*.cfg "$work/"
cd "$work"
for spec in 'baseline|0|No error has been found.' 'branch|12|Invariant Fresh is violated.' 'glitch|12|Invariant Coherent is violated.' 'disposed|12|Invariant Disposed is violated.'; do
 IFS='|' read -r config expected pattern <<< "$spec"
 status=0; output="$("$tla" -config "$config.cfg" Signals.tla 2>&1)" || status=$?
 if [[ $status != "$expected" ]] || ! grep -Fq "$pattern" <<< "$output"; then printf '%s\n' "$output"; exit 1; fi
 printf '%s: %s\n' "$config" "$pattern"
 grep -E '^[0-9]+ states generated' <<< "$output"
done
