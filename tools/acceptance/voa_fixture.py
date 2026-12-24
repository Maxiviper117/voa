"""Read the fresh measurements emitted by native Go acceptance probes."""
import json
import os
from pathlib import Path


class Borders:
    def set_backend(self, backend: str):
        if backend not in ("cpu", "gpu"):
            raise ValueError(backend)
        path = Path(os.environ["VOA_BORDER_DIR"]) / (backend + ".json")
        self.report = json.loads(path.read_text())

    def set_scale(self, scale: str):
        self.scale = scale

    def worst_corner(self):
        return self.report["WorstCorner"][self.scale]

    def center_error(self):
        return self.report["CenterError"]

    def ring_error(self):
        return self.report["RingError"]


class CPUPresentation:
    def set_expected_backend(self, expected_backend: str):
        path = Path(os.environ["VOA_CPU_PRESENT_REPORT"]) / "surface.json"
        self.report = json.loads(path.read_text())
        actual = self.report["Backend"]
        allowed = {"x11-shm", "win32-dib"} if expected_backend == "desktop" else {expected_backend}
        if actual not in allowed:
            raise ValueError(f"Expected {allowed}, got {actual}")
        if self.report["EditBytes"] <= 0:
            raise ValueError("No edited pixels presented")

    def full_bytes(self):
        return self.report["FullBytes"]

    def edit_bytes(self):
        return self.report["EditBytes"]

    def expose_bytes(self):
        return self.report["ExposeBytes"]

    def resize_bytes(self):
        return self.report["ResizeBytes"]

    def pixel_exact(self):
        return int(self.report["Exact"])

    def idle_skipped(self):
        return int(self.report["Idle"])

    def no_sdl_resources(self):
        return int(self.report["NoSDLResources"])
