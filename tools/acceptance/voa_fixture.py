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
