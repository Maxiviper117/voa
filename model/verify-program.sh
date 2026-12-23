#!/usr/bin/env bash
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
dir="$(mktemp -d)"; trap 'rm -rf -- "$dir"' EXIT
cp "$src/Admission.tla" "$src"/admission-*.cfg "$src/Program.tla" "$src/Projection.tla" "$src"/program-*.cfg "$src"/projection-*.cfg "$dir/"
cd "$dir"
for module in Program Projection; do
 for mode in 0 1 2 3; do
  expected=12
  pattern='Invariant Safe is violated.'
  if [[ $mode == 0 ]]; then
   expected=0
   pattern='No error has been found.'
  elif [[ $module == Program && $mode == 1 ]]; then
   expected=13
   pattern='Temporal property Progress was violated.'
  fi
  status=0
  output="$("$tla" -config "${module,,}-$mode.cfg" "$module.tla" 2>&1)" || status=$?
  if [[ $status != "$expected" ]] || ! grep -Fq "$pattern" <<< "$output"; then
   printf '%s\n' "$output"
   exit 1
  fi
  printf '%s %s  %s\n' "$module" "$mode" "$pattern"
 done
done

for spec in '0|0|No error has been found.' \
 '1|12|Invariant Compatible is violated.' \
 '2|12|Invariant Compatible is violated.' \
 '3|13|Temporal property Settles was violated.' \
 '4|12|Invariant ExactReceipt is violated.' \
 '5|12|Invariant Once is violated.'; do
 IFS='|' read -r mode expected pattern <<< "$spec"
 status=0
 output="$("$tla" -config "admission-$mode.cfg" Admission.tla 2>&1)" || status=$?
 if [[ $status != "$expected" ]] || ! grep -Fq "$pattern" <<< "$output"; then
  printf '%s\n' "$output"
  exit 1
 fi
 printf 'Admission %s  %s\n' "$mode" "$pattern"
done
