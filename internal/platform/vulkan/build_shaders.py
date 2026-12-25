"""Regenerate the checked-in SPIR-V C header from the Voa shader source."""
from pathlib import Path
import struct
import subprocess
import tempfile

root = Path(__file__).resolve().parent
lines = [
    "/* Generated from solid.vert and solid.frag by glslangValidator. */",
    "#ifndef VOA_VULKAN_SOLID_SPV_H",
    "#define VOA_VULKAN_SOLID_SPV_H",
    "#include <stdint.h>",
]
with tempfile.TemporaryDirectory() as work:
    for stage in ("vert", "frag"):
        binary = Path(work) / f"solid.{stage}.spv"
        subprocess.run(["glslangValidator", "-V", str(root / f"solid.{stage}"),
                        "-o", str(binary)], check=True)
        subprocess.run(["spirv-val", str(binary)], check=True)
        data = binary.read_bytes()
        words = struct.unpack(f"<{len(data) // 4}I", data)
        lines.append(f"static const uint32_t solid_{stage}[]={{")
        for i in range(0, len(words), 8):
            lines.append("    " + ",".join(f"0x{word:08x}" for word in words[i:i + 8]) + ",")
        lines.append("};")
(root / "solid_spv.h").write_text("\n".join(lines + ["#endif"]) + "\n")
