"""Generate Voa's original geometric fixture font; not a general-purpose font."""
from pathlib import Path
from tempfile import TemporaryDirectory
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.designspaceLib import DesignSpaceDocument, AxisDescriptor, SourceDescriptor
from fontTools.varLib import build

def master(path, weight):
    cps = {ord(c): f"u{ord(c):04x}" for c in "Mação Count:0123456789Independent"}
    names = [".notdef"] + sorted(set(cps.values()))
    fb = FontBuilder(1000, isTTF=True)
    fb.setupGlyphOrder(names)
    fb.setupCharacterMap(cps)
    glyphs = {}
    metrics = {}
    for i, name in enumerate(names):
        pen = TTGlyphPen(None)
        if name != cps[32]:
            w = 80 + weight // 5
            for points in [[(80,0),(80+w,0),(80+w,700),(80,700)],
                           [(80+w,300+i%5*60),(500,300+i%5*60),(500,300+i%5*60+w),(80+w,300+i%5*60+w)]]:
                pen.moveTo(points[0])
                for p in points[1:]: pen.lineTo(p)
                pen.closePath()
        glyphs[name] = pen.glyph()
        metrics[name] = (600, 80)
    fb.setupGlyf(glyphs)
    fb.setupHorizontalMetrics(metrics)
    fb.setupHorizontalHeader(ascent=800, descent=-200)
    fb.setupNameTable({"familyName":"Voa Original Fixture", "styleName":"Regular",
                       "uniqueFontIdentifier":f"VoaOriginalFixture-{weight}",
                       "fullName":"Voa Original Fixture", "psName":"VoaOriginalFixture"})
    fb.setupOS2(sTypoAscender=800,sTypoDescender=-200,usWinAscent=800,usWinDescent=200,usWeightClass=weight)
    fb.setupPost()
    fb.font["head"].created=fb.font["head"].modified=0
    fb.font.recalcTimestamp=False
    fb.save(path)

with TemporaryDirectory() as tmp:
    ds=DesignSpaceDocument()
    axis=AxisDescriptor(); axis.name="Weight"; axis.tag="wght"; axis.minimum=400; axis.default=400; axis.maximum=700
    ds.addAxis(axis)
    for w in (400,700):
        path=Path(tmp)/f"{w}.ttf"; master(path,w)
        source=SourceDescriptor(); source.path=str(path); source.name=str(w); source.location={"Weight":w}
        if w==400: source.copyInfo=True; source.copyLib=True; source.copyFeatures=True
        ds.addSource(source)
    font,_,_=build(ds)
    font.recalcTimestamp=False
    font.save(Path(__file__).with_name("voa-fixture.ttf"))
