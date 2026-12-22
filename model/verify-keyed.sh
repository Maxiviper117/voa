#!/usr/bin/env bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
dir="$(mktemp -d)"; trap 'rm -rf -- "$dir"' EXIT
cp "$src/KeyedRows.tla" "$src"/keyed*.cfg "$dir/"
cd "$dir"
for spec in 'keyed|0|No error has been found.' 'keyed-reorder|12|Invariant FocusByID is violated.' 'keyed-dispose|12|Invariant NoLeakedSubscription is violated.' 'keyed-patch|12|Invariant NoUnrelatedPatch is violated.' 'keyed-caret|12|Invariant CaretByID is violated.'; do
 IFS='|' read -r config expected pattern <<< "$spec"
 status=0; output="$("$tla" -config "$config.cfg" KeyedRows.tla 2>&1)" || status=$?
 if [[ $status != "$expected" ]] || ! grep -Fq "$pattern" <<< "$output"; then printf '%s\n' "$output"; exit 1; fi
 printf '%s: %s\n' "$config" "$pattern";grep -E '^[0-9]+ states generated' <<< "$output"
done
