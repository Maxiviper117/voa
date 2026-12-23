#!/usr/bin/env bash
set -euo pipefail
dir="$(cd "$(dirname "$0")" && pwd)"
tla="$(realpath "$(command -v "${TLA:-tla}")")"
logs=""
if [[ -n "${LOG_DIR:-}" ]]; then mkdir -p "$LOG_DIR"; logs="$(realpath "$LOG_DIR")"; fi
out="$(mktemp -d)"
trap 'rm -rf -- "$out"' EXIT
cd "$out"
cp "$dir"/{Requests,Publish,Scope,Effects,Features,Ingress,Progress,SaveOutcome}.tla "$dir"/*.cfg .
for spec in \
 'Requests|0|No error has been found.' \
 'Requests|1|Invariant Fresh is violated.' \
 'Requests|2|Invariant Fresh is violated.' \
 'Requests|3|Invariant Fresh is violated.' \
 'Requests|4|Invariant Fresh is violated.' \
 'Requests|5|Invariant CurrentSettles is violated.' \
 'Publish|0|No error has been found.' \
 'Publish|1|Invariant AtomicPublication is violated.' \
 'Publish|2|Invariant MonotonicPresentation is violated.' \
 'Publish|3|Invariant SingleAuthority is violated.' \
 'Scope|0|No error has been found.' \
 'Scope|1|Invariant FreshEvents is violated.' \
 'Scope|2|Invariant Scoped is violated.' \
 'Scope|3|Invariant ReplayPure is violated.' \
 'Effects|0|No error has been found.' \
 'Effects|1|Invariant IssuedAfterCommit is violated.' \
 'Effects|2|Invariant AtMostOnce is violated.' \
 'Features|0|No error has been found.' \
 'Features|1|Invariant CorrectRouting is violated.' \
 'Features|2|Invariant CorrectRouting is violated.' \
 'Features|3|Invariant CorrectRouting is violated.' \
 'Features|4|Invariant CorrectRouting is violated.' \
 'Ingress|0|No error has been found.' \
 'Ingress|1|Invariant NoLoss is violated.' \
 'Ingress|2|Invariant Shutdown is violated.' \
 'Ingress|3|Invariant NoDuplicate is violated.' \
 'Progress|0|No error has been found.' \
 'Progress|1|Temporal property CompletionProgress was violated.' \
 'Progress|2|Temporal properties CompletionProgress and InputProgress were violated.' \
 'SaveOutcome|0|No error has been found.' \
 'SaveOutcome|1|Invariant AtMostOneWrite is violated.' \
 'SaveOutcome|2|Invariant HonestSuccess is violated.' \
 'SaveOutcome|3|Invariant HonestUnknown is violated.'; do
 IFS='|' read -r module mode pattern <<< "$spec"
 expected=12; [[ "$mode" == 0 ]] && expected=0
 [[ "$module" == Progress && "$mode" != 0 ]] && expected=13
 status=0
 "$tla" "$module.tla" -config "$module-$mode.cfg" -noTE >result.log 2>&1 || status=$?
 if [[ -n "$logs" ]]; then cp result.log "$logs/$module-$mode.log"; printf "%s\n" "$status" > "$logs/$module-$mode.exit"; fi
 if [[ "$status" != "$expected" ]] || ! grep -Fq "$pattern" result.log; then cat result.log; exit 1; fi
 printf '%-12s %s\n' "$module-$mode" "$pattern"
 grep -E '^[0-9]+ states generated' result.log
done
