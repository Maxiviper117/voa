#!/usr/bin/env python3
"""Assemble actual GPU glyph captures beside Pillow/FreeType hinted masks.

The cases use identical requested pixel sizes and unhinted hmtx advances.
Panel annotations and magnification are only for display.
"""
import argparse
import json
from pathlib import Path
from PIL import Image, ImageDraw, ImageFont

p=argparse.ArgumentParser()
p.add_argument("font")
p.add_argument("results")
args=p.parse_args()
d=Path(args.results)
font_fixture=json.loads((d/"dejavu-sans.json").read_text())
glyphs={g["label"]:g for g in font_fixture["glyphs"]}
vec=Image.open(d/"glyph-vector-specimen.png").convert("RGB")
lin=Image.open(d/"glyph-vector-linear-specimen.png").convert("RGB")
bg=(247,249,251)
ink=(24,36,58)
hinted=Image.new("RGB",vec.size,bg)
draw=ImageDraw.Draw(hinted)
text="Voa Agile 0123"
sizes=[10,12,14,18,24]
for i,size in enumerate(sizes):
    font=ImageFont.truetype(args.font,size)
    x=30.25
    baseline=226+i*26
    for ch in text:
        if ch==" ":
            x+=size*.33
        else:
            draw.text((x,baseline),ch,font=font,fill=ink,anchor="ls")
            x+=glyphs[ch]["advance"]*size
hinted.save(d/"glyph-freetype-hinted-specimen.png")
# Actual text at native pixels, then magnified nearest-neighbor samples.
label=ImageFont.truetype(args.font,15)
small=ImageFont.truetype(args.font,13)
out=Image.new("RGB",(990,650),(255,255,255))
od=ImageDraw.Draw(out)
od.text((16,10),"TrueType DejaVu Sans — actual vector GPU / FreeType hinted samples",fill=ink,font=label)
panels=[("GPU quadratic / encoded",vec),("GPU quadratic / linear",lin),("Hinted FreeType",hinted)]
for j,(title,im) in enumerate(panels):
    col=16+j*325
    od.text((col,40),title,fill=ink,font=small)
    native=im.crop((24,211,280,338))
    out.paste(native,(col,64))
    for i,size in enumerate([10,12,14]):
        baseline=226+i*26
        crop=im.crop((29,baseline-size-1,100,baseline+4))
        crop=crop.resize((crop.width*4,crop.height*4),Image.Resampling.NEAREST)
        y=215+i*134
        od.text((col,y),f"{size} px · magnified 4×",font=small,fill=ink)
        out.paste(crop,(col,y+22))
out.save(d/"glyph-hinting-comparison.png")
# Simple contrast summary: unlike sharpness, this is not a quality score.
# Compare number of pixels with strong dark coverage at each requested size.
for i,size in enumerate(sizes):
    baseline=226+i*26
    vals=[]
    for title,im in panels:
        crop=im.crop((24,baseline-size-1,280,baseline+5))
        vals.append(sum(1 for r,g,b in crop.getdata() if (r+g+b)<3*128))
    print(f"{size:2}px strong dark pixels (encoded vector / linear vector / hinted): {vals}")
