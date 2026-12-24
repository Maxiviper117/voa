"""Original synthetic variable font with a genuine opsz axis for Voa tests.

Uses the earlier geometric (not copied) master generator. Small optical sizes
have thick, wide forms; large sizes have delicate, compact forms. It makes no
claim about a real commercial typeface's design choices.
"""
import argparse
from pathlib import Path
from importlib.machinery import SourceFileLoader
from fontTools.ttLib import TTFont
from fontTools.designspaceLib import AxisDescriptor, DesignSpaceDocument, SourceDescriptor
from fontTools.varLib import build


def main():
    parser=argparse.ArgumentParser()
    parser.add_argument("directory",type=Path)
    out=parser.parse_args().directory.resolve()
    out.mkdir(parents=True,exist_ok=True)
    masters=out/"masters"
    masters.mkdir(exist_ok=True)
    # The original generator is local source, not an external font library.
    probe=SourceFileLoader("voa_master_fixture",str(Path(__file__).with_name("make-variable-probe.py"))).load_module()
    ds=DesignSpaceDocument()
    axis=AxisDescriptor()
    axis.name,axis.tag="Optical Size","opsz"
    axis.minimum,axis.default,axis.maximum=8,14,72
    ds.addAxis(axis)
    for opsz,wght in ((8,900),(14,400),(72,100)):
        path=masters/f"opsz-{opsz}.ttf"
        probe.master(path,wght,100)
        f=TTFont(path)
        names=f["name"]
        for n in names.names:
            if n.nameID in (1,3,4,6):
                value={1:"Voa Optical Probe",3:f"VoaOpticalProbe-{opsz}",4:"Voa Optical Probe",6:"VoaOpticalProbe"}[n.nameID]
                names.setName(value,n.nameID,n.platformID,n.platEncID,n.langID)
        f["OS/2"].usWeightClass=400
        f.save(path)
        f.close()
        src=SourceDescriptor()
        src.path=str(path)
        src.name=f"opsz-{opsz}"
        src.familyName="Voa Optical Probe"
        src.styleName=src.name
        src.location={"Optical Size":opsz}
        if opsz==14:
            src.copyInfo=src.copyLib=src.copyFeatures=True
        ds.addSource(src)
    font,_,_=build(ds)
    font.save(out/"VoaOpticalProbe.ttf")


if __name__=="__main__":
    main()
