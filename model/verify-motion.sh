#!/usr/bin/env bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
dir="$(mktemp -d)"; trap 'rm -rf -- "$dir"' EXIT
cp "$src/Motion.tla" "$src/MotionQueue.tla" "$src"/motion*.cfg "$dir/"
cd "$dir"
for spec in 'motion|0|No error has been found.' 'motion-stale|12|Invariant NoStaleOrDisposedWrite is violated.' 'motion-disposed|12|Invariant NoStaleOrDisposedWrite is violated.' 'motion-jump|12|Invariant RetargetContinuity is violated.';do
 IFS='|' read -r config expected pattern <<< "$spec"
 status=0;output="$("$tla" -config "$config.cfg" Motion.tla 2>&1)" || status=$?
 if [[ $status != "$expected" ]] || ! grep -Fq "$pattern" <<< "$output";then printf '%s\n' "$output";exit 1;fi
 printf '%s: %s\n' "$config" "$pattern";grep -E '^[0-9]+ states generated' <<< "$output"
done
"$tla" -config motion-queue.cfg MotionQueue.tla
