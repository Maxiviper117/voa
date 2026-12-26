#!/usr/bin/env bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
dir="$(mktemp -d)"; trap 'rm -rf -- "$dir"' EXIT
cp "$src/AndroidSemanticChoices.tla" "$src"/android-semantic-choices-*.cfg "$dir/"
cd "$dir"
for mode in $(seq 0 6); do
 expected=12; pattern='Invariant Correct is violated.'
 if [[ $mode == 0 ]]; then expected=0; pattern='No error has been found.'; fi
 status=0; output="$("$tla" -config "android-semantic-choices-$mode.cfg" AndroidSemanticChoices.tla 2>&1)" || status=$?
 if [[ $status != "$expected" ]] || ! grep -Fq "$pattern" <<< "$output"; then printf '%s\n' "$output"; exit 1; fi
 printf 'android-semantic-choices-%s: %s\n' "$mode" "$pattern"
 if [[ $mode == 0 ]]; then printf '%s\n' "$output" | grep -E 'states|distinct' | tail -3; fi
done
