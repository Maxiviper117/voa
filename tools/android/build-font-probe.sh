#!/usr/bin/env bash
# Build the API31+ Android native glyph-mask/scene SurfaceView probe.
set -euo pipefail
exec bash "$(dirname "$0")/build-java-probe.sh" font "$@"
