#!/usr/bin/env bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
dir="$(mktemp -d)";trap 'rm -rf -- "$dir"' EXIT
cp "$src"/BehaviorBridge.tla "$src"/behavior-bridge-*.cfg "$dir/"
cd "$dir"
for m in 0 1 2;do
 status=0;output="$("$tla" -config "behavior-bridge-$m.cfg" BehaviorBridge.tla 2>&1)" || status=$?
 if [[ $m == 0 ]]; then expected=0;pattern='No error has been found.';else expected=12;pattern='Invariant ActionSafety is violated.';fi
 [[ $status == "$expected" ]] && grep -Fq "$pattern" <<< "$output" || { printf '%s\n' "$output";exit 1; }
 echo "Mode $m: $pattern";grep -E '^[0-9]+ states generated' <<< "$output"
done
