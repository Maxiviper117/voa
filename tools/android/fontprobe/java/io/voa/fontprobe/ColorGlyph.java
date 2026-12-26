package io.voa.fontprobe;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;

// Color capability belongs to the actual selected SFNT face, not the Unicode
// scalar or requested family. A candidate may contain ordinary glyphs too.
final class ColorGlyph {
    static final int FLAG = 0x80000000;
    private static boolean in(ByteBuffer b,long off,long size) {
        return off >= 0 && size >= 0 && off <= b.limit() && size <= b.limit()-off;
    }
    private static long u(ByteBuffer b,int offset) {
        return Integer.toUnsignedLong(b.getInt(offset));
    }
    static boolean capable(ByteBuffer data,int index) {
        if (data == null || index < 0) throw new IllegalArgumentException("font bytes");
        ByteBuffer b=data.asReadOnlyBuffer().order(ByteOrder.BIG_ENDIAN);
        if (!in(b,0,12)) throw new IllegalArgumentException("font header");
        long off=0;
        if (b.getInt(0)==0x74746366) {
            long count=u(b,8);
            if (count<1 || count>4096 || index>=count || !in(b,12,count*4))
                throw new IllegalArgumentException("font collection");
            off=u(b,12+4*index);
        } else if (index!=0) throw new IllegalArgumentException("font index");
        if (!in(b,off,12)) throw new IllegalArgumentException("font face");
        int signature=b.getInt((int)off);
        if (signature!=0x00010000 && signature!=0x4f54544f && signature!=0x74727565)
            throw new IllegalArgumentException("font signature");
        int count=Short.toUnsignedInt(b.getShort((int)off+4));
        if (count<1 || count>4096 || !in(b,off+12,16L*count))
            throw new IllegalArgumentException("font directory");
        boolean color=false;
        for (int i=0;i<count;i++) {
            int p=(int)(off+12+16L*i);
            if (!in(b,u(b,p+8),u(b,p+12))) throw new IllegalArgumentException("font table");
            switch (b.getInt(p)) {
                case 0x434f4c52: // COLR
                case 0x43424454: // CBDT
                case 0x73626978: // sbix
                case 0x53564720: // SVG
                    color=true;
            }
        }
        return color;
    }

    // Android documents ARGB_8888 raw buffer words as AABBGGRR.
    // copyPixelsToBuffer preserves premultiplication. Convert words without
    // getPixels' lossy unpremultiply/re-premultiply round trip.
    static int argb(int abgr) {
        int a=abgr>>>24, b=(abgr>>>16)&255, g=(abgr>>>8)&255, r=abgr&255;
        if (r>a || g>a || b>a) throw new IllegalArgumentException("non-premultiplied glyph");
        return (a<<24)|(r<<16)|(g<<8)|b;
    }
}
