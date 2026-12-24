"""Create a tiny original two-axis outline font for metric/cache regressions.

The block glyphs are synthetic geometric test fixtures; no third-party font
outlines or data are used. Requires fontTools. Writes only inside output dir.
"""
import argparse
from pathlib import Path
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.designspaceLib import AxisDescriptor, DesignSpaceDocument, SourceDescriptor
from fontTools.varLib import build


def rect(p, x, y, w, h):
    p.moveTo((x, y))
    p.lineTo((x + w, y))
    p.lineTo((x + w, y + h))
    p.lineTo((x, y + h))
    p.closePath()


def master(path, weight, width):
    scale = width / 100
    stroke = round(45 + (weight - 100) * 0.16)
    st = round(stroke * scale)
    left = round(50 * scale)
    right = round(500 * scale) - st
    fb = FontBuilder(1000, isTTF=True)
    order = [".notdef", "space", "H", "I", "A"]
    fb.setupGlyphOrder(order)
    fb.setupCharacterMap({32: "space", 72: "H", 73: "I", 65: "A"})
    glyphs = {}
    metrics = {}
    for name in order:
        p = TTGlyphPen(None)
        if name == "H":
            rect(p, left, 0, st, 700)
            rect(p, right, 0, st, 700)
            rect(p, left+st, 330, right-left-st, stroke)
        elif name == "I":
            rect(p, round(225*scale), 0, st, 700)
        elif name == "A":
            rect(p, left, 0, st, 700)
            rect(p, right, 0, st, 700)
            rect(p, left+st, 700-stroke, right-left-st, stroke)
            rect(p, left+st, 310, right-left-st, stroke)
        elif name == ".notdef":
            rect(p, left, 0, st, 700)
            rect(p, right, 0, st, 700)
        glyphs[name] = p.glyph()
        advance = round((600 + (weight - 400) * 0.05)*scale)
        if name == "space":
            advance = round(300*scale)
        metrics[name] = (advance, glyphs[name].xMin if hasattr(glyphs[name], "xMin") else 0)
    # LSB matches all actual contours; the masters produce compatible glyphs.
    metrics["H"]=(metrics["H"][0],left)
    metrics["A"]=(metrics["A"][0],left)
    metrics["I"]=(metrics["I"][0],round(225*scale))
    metrics[".notdef"]=(metrics[".notdef"][0],left)
    fb.setupGlyf(glyphs)
    fb.setupHorizontalMetrics(metrics)
    fb.setupHorizontalHeader(ascent=800, descent=-200)
    fb.setupNameTable({
        "familyName":"Voa Variable Probe",
        "styleName":"Regular",
        "uniqueFontIdentifier":f"VoaVariableProbe-{weight}-{width}",
        "fullName":"Voa Variable Probe",
        "psName":"VoaVariableProbe",
        "version":"Version 1.000",
        "licenseDescription":"Original Voa synthetic test fixture (MIT).",
    })
    fb.setupOS2(sTypoAscender=800, sTypoDescender=-200, usWinAscent=800,
                usWinDescent=200, sTypoLineGap=0, usWeightClass=weight)
    fb.setupPost()
    fb.save(path)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("directory", type=Path)
    args = parser.parse_args()
    out = args.directory.resolve()
    out.mkdir(parents=True, exist_ok=True)
    masters = out / "masters"
    masters.mkdir(exist_ok=True)
    ds = DesignSpaceDocument()
    for name, tag, mn, d, mx in [
        ("Weight","wght",100,400,900),
        ("Width","wdth",75,100,125),
    ]:
        axis = AxisDescriptor()
        axis.name, axis.tag = name, tag
        axis.minimum, axis.default, axis.maximum = mn,d,mx
        ds.addAxis(axis)
    for weight,width in [(400,100),(100,100),(900,100),(400,75),(400,125),
                         (100,75),(100,125),(900,75),(900,125)]:
        path = masters / f"master-{weight}-{width}.ttf"
        master(path,weight,width)
        src=SourceDescriptor()
        src.path = str(path)
        src.name = f"{weight}-{width}"
        src.familyName = "Voa Variable Probe"
        src.styleName = src.name
        src.location = {"Weight":weight,"Width":width}
        if (weight,width)==(400,100):
            src.copyInfo=src.copyLib=src.copyFeatures=True
        ds.addSource(src)
    font, _, _ = build(ds)
    font.save(out/"VoaVariableProbe.ttf")


if __name__ == "__main__":
    main()
