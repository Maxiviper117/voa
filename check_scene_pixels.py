from pathlib import Path
from PIL import Image,ImageChops
import sys
p=Path(sys.argv[1] if len(sys.argv)>1 else "artifacts")
a=Image.open(p/"unified-after.png").convert("RGB")
b=Image.open(p/"unified-reference.png").convert("RGB")
assert a.size==(1240,880) and ImageChops.difference(a,b).getbbox() is None
assert a.getpixel((5,5))==(15,23,42) and a.getpixel((1235,875))==(2,6,23)
region=a.crop((325,325,1080,347))
assert sum(1 for r,g,b in region.getdata() if b>240 and 140<r<190 and 160<g<210)>10
print("Resized output equals full reference; corners and focused caret visible")
