#!/usr/bin/env bash
# Build the interactive app.Program SurfaceView probe.
set -euo pipefail
exec bash "$(dirname "$0")/build-java-probe.sh" app "$@"
