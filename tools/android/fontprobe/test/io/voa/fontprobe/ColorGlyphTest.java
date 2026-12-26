package io.voa.fontprobe;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;

public final class ColorGlyphTest {
    static void check(boolean v) { if (!v) throw new AssertionError("color glyph"); }
    static ByteBuffer font(int tag) {
        ByteBuffer b=ByteBuffer.allocate(32).order(ByteOrder.BIG_ENDIAN);
        b.putInt(0,0x00010000); b.putShort(4,(short)1);
        b.putInt(12,tag); b.putInt(20,28); b.putInt(24,4); return b;
    }
    public static void main(String[] args) {
        check(!ColorGlyph.capable(font(0x676c7966),0));
        for (int tag:new int[]{0x434f4c52,0x43424454,0x73626978,0x53564720}) {
            check(ColorGlyph.capable(font(tag),0));
        }
        ByteBuffer b=font(0x434f4c52);
        for(int n=0;n<32;n++) {
            ByteBuffer t=b.duplicate(); t.limit(n);
            try { ColorGlyph.capable(t,0); throw new AssertionError("truncated"); }
            catch(IllegalArgumentException expected) {}
        }
        ByteBuffer t=ByteBuffer.allocate(64).order(ByteOrder.BIG_ENDIAN);
        t.putInt(0,0x74746366);t.putInt(8,1);t.putInt(12,16);
        t.position(16);t.put(b.duplicate());t.putInt(36,44);
        check(ColorGlyph.capable(t,0));
        check(ColorGlyph.argb(0x80402010)==0x80102040);
        check(ColorGlyph.argb(0xff0000ff)==0xffff0000);
        check(ColorGlyph.argb(0)==0);
        try { ColorGlyph.argb(0x80000081); throw new AssertionError("nonpremul"); }
        catch(IllegalArgumentException expected) {}
        System.out.println("Color glyph SFNT/TTC, truncations and native packed words passed");
    }
}
