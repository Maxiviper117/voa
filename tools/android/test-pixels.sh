#!/usr/bin/env bash
set -euo pipefail
dir="$(cd "$(dirname "$0")" && pwd)"
out="$(mktemp -d)"; trap 'rm -rf -- "$out"' EXIT
"${HOST_CC:-cc}" -std=c11 -O3 -Wall -Wextra -Werror "$dir/test-pixels.c" -o "$out/test-pixels"
"$out/test-pixels"
