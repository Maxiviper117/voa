#!/usr/bin/env bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
dir="$(mktemp -d)"; trap 'rm -rf -- "$dir"' EXIT
cp "$src/NativeHostSelection.tla" "$src"/native-host-selection-*.cfg "$dir/"
cd "$dir"
for spec in '0|0|No error has been found.' '1|12|Invariant Correct is violated.' '2|12|Invariant Correct is violated.' '3|12|Invariant Correct is violated.' '4|12|Invariant Correct is violated.' '5|12|Invariant Correct is violated.'; do
 IFS='|' read -r mode expected pattern <<< "$spec"
 status=0; output="$("$tla" -config "native-host-selection-$mode.cfg" NativeHostSelection.tla 2>&1)" || status=$?
 if [[ $status != "$expected" ]] || ! grep -Fq "$pattern" <<< "$output"; then printf '%s\n' "$output"; exit 1; fi
 printf 'native-host-selection-%s: %s\n' "$mode" "$pattern"
done
