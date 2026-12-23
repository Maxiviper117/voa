#!/usr/bin/env python3
"""Compare identically named PNG frames. Requires Pillow and NumPy."""
import argparse
import json
from pathlib import Path

import numpy as np
from PIL import Image

parser = argparse.ArgumentParser()
parser.add_argument("reference", type=Path)
parser.add_argument("candidate", type=Path)
args = parser.parse_args()
paths = sorted(args.reference.glob("*.png"))
if not paths or {p.name for p in paths} != {p.name for p in args.candidate.glob("*.png")}:
    raise SystemExit("frame names differ or are empty")
pixels = changed = over10 = error = maximum = 0
for path in paths:
    with Image.open(path) as ref, Image.open(args.candidate / path.name) as candidate:
        a = np.asarray(ref.convert("RGB"), dtype=np.int16)
        b = np.asarray(candidate.convert("RGB"), dtype=np.int16)
    if a.shape != b.shape:
        raise SystemExit(f"size mismatch: {path.name}")
    diff = np.abs(a - b)
    pixels += a.shape[0] * a.shape[1]
    error += int(diff.sum())
    changed += int(np.any(diff > 0, axis=2).sum())
    over10 += int(np.any(diff > 10, axis=2).sum())
    maximum = max(maximum, int(diff.max()))
print(json.dumps({"frames": len(paths), "rgb_mae": error / (pixels * 3),
                  "changed_pixel_percent": changed * 100 / pixels,
                  "over_10_pixel_percent": over10 * 100 / pixels,
                  "max_channel_error": maximum}, indent=2))
