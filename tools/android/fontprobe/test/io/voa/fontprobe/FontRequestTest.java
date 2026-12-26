package io.voa.fontprobe;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.Random;

public final class FontRequestTest {
    private static void require(boolean condition) {
        if (!condition) throw new AssertionError("font request contract");
    }
    private static void reject(String family, String axes) {
        try {
            new FontRequest(family, axes);
            throw new AssertionError("accepted invalid request");
        } catch (IllegalArgumentException expected) {
            // Fail closed before changing native paint or identities.
        }
    }

    // Minimal synthetic table directories and fvar data; no external fonts
    // or Android runtime involved. Table offsets are absolute in TTC.
    private static ByteBuffer font(boolean collection) {
        ByteBuffer b = ByteBuffer.allocate(160).order(ByteOrder.BIG_ENDIAN);
        int sfnt = collection ? 32 : 0;
        if (collection) {
            b.putInt(0, 0x74746366);
            b.putInt(4, 0x00010000);
            b.putInt(8, 1);
            b.putInt(12, sfnt);
        }
        b.putInt(sfnt, 0x00010000);
        b.putShort(sfnt+4, (short)1);
        b.putInt(sfnt+12, 0x66766172);
        b.putInt(sfnt+20, 96);
        b.putInt(sfnt+24, 56);
        b.putShort(96, (short)1);
        b.putShort(98, (short)0);
        b.putShort(100, (short)16);
        b.putShort(104, (short)2);
        b.putShort(106, (short)20);
        b.putInt(112, 0x77676874); // wght
        b.putInt(116, 100 << 16); b.putInt(120, 400 << 16); b.putInt(124, 900 << 16);
        b.putInt(132, 0x77647468); // wdth
        b.putInt(136, 75 << 16); b.putInt(140, 100 << 16); b.putInt(144, 125 << 16);
        return b;
    }

    public static void main(String[] args) {
        require(FontRequest.validCoordinate(-123.5f));
        require(!FontRequest.validCoordinate(Float.NaN));
        require(!FontRequest.validCoordinate(Float.POSITIVE_INFINITY));
        require(!FontRequest.validCoordinate(1 << 25));
        FontRequest empty = new FontRequest("", "");
        require(empty.matches(new String[0], new float[0]));
        FontRequest request = new FontRequest("serif", "wdth=95,wght=550");
        require(request.matches(new String[]{"wght", "opsz", "wdth"}, new float[]{550, 14, 95}));
        require(!request.matches(new String[]{"wght"}, new float[]{550}));
        require(!request.matches(new String[]{"wght", "wdth"}, new float[]{549, 95}));
        require(!request.matches(new String[]{"wght", "wdth", "wght"}, new float[]{550, 95, 550}));
        require(!request.matches(new String[]{"wght", "wdth"}, new float[]{550}));
        require(request.supports(font(false), 0));
        require(request.supports(font(true), 0));
        require(!request.supports(font(true), 1));
        require(!request.supports(font(false), 1));
        require(!new FontRequest("serif", "wght=1000").supports(font(false), 0));
        require(!new FontRequest("serif", "opsz=14").supports(font(false), 0));
        ByteBuffer truncated = font(false);
        truncated.limit(139);
        require(!request.supports(truncated, 0));
        ByteBuffer invalid = font(false);
        invalid.putInt(20, -1);
        require(!request.supports(invalid, 0));
        ByteBuffer duplicate = font(false);
        duplicate.putInt(132, 0x77676874);
        require(!request.supports(duplicate, 0));
        ByteBuffer reversed = font(false);
        reversed.putInt(116, 500 << 16);
        require(!request.supports(reversed, 0));
        String a = FontRequest.axisIdentity(new String[]{"wght", "wdth"}, new float[]{550, 95});
        String b = FontRequest.axisIdentity(new String[]{"wdth", "wght"}, new float[]{95, 550});
        require(a.equals(b));
        require(!a.equals(FontRequest.axisIdentity(new String[]{"wght", "wdth"}, new float[]{551, 95})));
        require(FontRequest.axisIdentity(new String[]{"slnt"}, new float[]{-0f}).equals(
                FontRequest.axisIdentity(new String[]{"slnt"}, new float[]{0f})));
        reject("", "wght=550");
        reject(" bad", "");
        reject("bad\nname", "");
        reject("\ud800", "");
        reject("serif", "wght=550,wght=600");
        reject("serif", "wght=550,wdth=95");
        reject("serif", "bad!=1");
        reject("serif", "wght=NaN");
        reject("serif", "wght=1e100");
        reject("serif", "wght=1e-100");
        reject("serif", "wght=400,");
        // Mutate synthetic SFNT/TTC headers and offsets. Range validation
        // must be a total bounded query even for malformed font data.
        Random random = new Random(41);
        for (int i = 0; i < 20000; ++i) {
            ByteBuffer mutated = font(random.nextBoolean());
            for (int j = 0; j < 4; ++j)
                mutated.put(random.nextInt(mutated.capacity()), (byte)random.nextInt());
            if ((i & 3) == 0) mutated.limit(random.nextInt(mutated.capacity()+1));
            request.supports(mutated, random.nextInt(3));
        }
        System.out.println("Android font request validation and exact effective-axis identity: passed (20,000 mutated table queries)");
    }
}
