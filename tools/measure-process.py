#!/usr/bin/env python3
"""Run one Linux benchmark command and record process CPU time and peak RSS."""
import json
import os
import subprocess
import sys
import time

if len(sys.argv) < 3:
    raise SystemExit("usage: measure-process.py REPORT.json COMMAND [ARGS...]")
start = time.monotonic()
child = subprocess.Popen(sys.argv[2:])
_, status, usage = os.wait4(child.pid, 0)
child.returncode = os.waitstatus_to_exitcode(status)
result = {
    "command": sys.argv[2:],
    "elapsed_seconds": time.monotonic() - start,
    "user_cpu_seconds": usage.ru_utime,
    "system_cpu_seconds": usage.ru_stime,
    "peak_rss_kib_linux": usage.ru_maxrss,
    "exit_code": child.returncode,
}
with open(sys.argv[1], "w", encoding="utf-8") as report:
    json.dump(result, report, indent=2)
    report.write("\n")
print(json.dumps(result, indent=2))
raise SystemExit(child.returncode)
