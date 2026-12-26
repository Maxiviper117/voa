#!/usr/bin/env bash
# Sourced by Android builders. Hold the canonical output directory lock
# until this builder and child processes inheriting the FD have exited.
voa_lock_output() {
    local output="$1"
    if ! command -v flock >/dev/null; then
        echo 'Android packaging requires flock (util-linux)' >&2
        return 1
    fi
    # Keep this inode permanently: removing a locked file allows a second
    # writer to lock a different inode at the same path. Append avoids
    # truncating an existing lock. The open FD is inherited by tools.
    exec {voa_output_lock_fd}>>"$output/.voa-build.lock"
    local status=0
    flock -n -E 75 "$voa_output_lock_fd" || status=$?
    if [[ "$status" == 75 ]]; then
        echo "Android output directory already has an active build: $output" >&2
    elif [[ "$status" != 0 ]]; then
        echo "Could not lock Android output directory: $output" >&2
    fi
    return "$status"
}
