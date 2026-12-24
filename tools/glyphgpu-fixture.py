#!/usr/bin/env python3
"""Extract selected quadratic outlines from a locally available TrueType font.

Uses fontTools only for test fixture generation, not at runtime. The result
contains a small set of outlines and font metrics; use an appropriately
licensed source font when sharing generated fixtures.
"""
import argparse
import json
from fontTools.ttLib import TTFont
from fontTools.pens.basePen import BasePen

class Outliner(BasePen):
    def __init__(self, glyphs, upm):
        super().__init__(glyphs)
        self.upm=upm
        self.curves=[]
        self.start=None
        self.current=None

    def point(self, p):
        return {"X":p[0]/self.upm,"Y":-p[1]/self.upm}

    def _moveTo(self,p):
        if self.current is not None:
            self._closePath()
        self.current=self.start=p

    def _lineTo(self,p):
        a=self.current
        self._qCurveToOne(((a[0]+p[0])/2,(a[1]+p[1])/2),p)

    def _qCurveToOne(self,c,b):
        self.curves.append({"A":self.point(self.current),"C":self.point(c),"B":self.point(b)})
        self.current=b

    def _curveToOne(self,a,b,c):
        raise ValueError("This probe accepts TrueType quadratic outlines only.")

    def _closePath(self):
        if self.current is not None and self.current!=self.start:
            self._lineTo(self.start)
        self.current=self.start=None

    def _endPath(self):
        self._closePath()

parser=argparse.ArgumentParser()
parser.add_argument("font")
parser.add_argument("output")
parser.add_argument("--characters",default="AVoagWeRIli1O0Bcdmytns0123&Q")
args=parser.parse_args()
font=TTFont(args.font)
cmap=font.getBestCmap()
glyphs=font.getGlyphSet()
upm=font["head"].unitsPerEm
result={"font":font["name"].getDebugName(1),"unitsPerEm":upm,"glyphs":[]}
for c in dict.fromkeys(args.characters):
    name=cmap[ord(c)]
    pen=Outliner(glyphs,upm)
    glyphs[name].draw(pen)
    result["glyphs"].append({"label":c,"advance":font["hmtx"][name][0]/upm,"outline":{"Curves":pen.curves}})
with open(args.output,"w",encoding="utf-8") as output:
    json.dump(result,output,indent=2)
