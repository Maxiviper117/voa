package io.voa.fontprobe;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.Arrays;

// Pure validation and identity helpers used by the real Android glyph
// provider. Keep Android API calls in GlyphProvider.
final class FontRequest {
    private static final int MAX_AXES = 64;
    final String family;
    final String[] tags;
    final float[] values;

    FontRequest(String family, String settings) {
        if (family == null || settings == null || family.length() > 256 ||
            !family.trim().equals(family) || settings.length() > 4096)
            throw new IllegalArgumentException("font request bounds");
        for (int i = 0; i < family.length();) {
            int cp = family.codePointAt(i);
            if (Character.isISOControl(cp) || (cp >= 0xd800 && cp <= 0xdfff))
                throw new IllegalArgumentException("font family");
            i += Character.charCount(cp);
        }
        this.family = family;
        if (settings.isEmpty()) {
            tags = new String[0];
            values = new float[0];
            return;
        }
        if (family.isEmpty()) throw new IllegalArgumentException("axes require family");
        String[] fields = settings.split(",", -1);
        if (fields.length > MAX_AXES) throw new IllegalArgumentException("too many axes");
        tags = new String[fields.length];
        values = new float[fields.length];
        for (int i = 0; i < fields.length; ++i) {
            String field = fields[i];
            if (field.length() < 6 || field.charAt(4) != '=')
                throw new IllegalArgumentException("font axis");
            String tag = field.substring(0, 4);
            if (!tag.matches("[A-Za-z0-9]{4}") ||
                (i > 0 && tags[i-1].compareTo(tag) >= 0))
                throw new IllegalArgumentException("noncanonical font axis");
            double source = Double.parseDouble(field.substring(5));
            float value = (float)source;
            if (!Double.isFinite(source) || !Float.isFinite(value) || (value == 0f && source != 0d))
                throw new IllegalArgumentException("axis value");
            tags[i] = tag;
            values[i] = value == 0f ? 0f : value;
        }
    }

    // Exact reported native float32 coordinates, not the requested axis
    // list alone, prove this face carries the requested settings.
    boolean matches(String[] actualTags, float[] actualValues) {
        if (actualTags.length != actualValues.length) return false;
        for (int i = 0; i < tags.length; ++i) {
            boolean found = false;
            for (int j = 0; j < actualTags.length; ++j) {
                if (tags[i].equals(actualTags[j])) {
                    if (found || values[i] != actualValues[j]) return false;
                    found = true;
                }
            }
            if (!found) return false;
        }
        return true;
    }

    // Paint's boolean only proves at least one axis is effective. Inspect
    // the actual selected Font's public, read-only SFNT/TTC buffer as well:
    // fvar must define every requested axis and admit its requested value.
    // No paths or whole-font copies, and bounded table/axis iteration.
    boolean supports(ByteBuffer data, int ttcIndex) {
        if (tags.length == 0) return true;
        if (data == null || ttcIndex < 0) return false;
        ByteBuffer b = data.asReadOnlyBuffer().order(ByteOrder.BIG_ENDIAN);
        if (!in(b, 0, 12)) return false;
        long sfnt = 0;
        if (b.getInt(0) == 0x74746366) { // ttcf
            long count = uint(b, 8);
            if (count < 1 || count > 4096 || ttcIndex >= count ||
                !in(b, 12, count * 4)) return false;
            sfnt = uint(b, 12 + 4*ttcIndex);
        } else if (ttcIndex != 0) return false;
        if (!in(b, sfnt, 12)) return false;
        int signature = b.getInt((int)sfnt);
        if (signature != 0x00010000 && signature != 0x4f54544f) return false;
        int tables = ushort(b, (int)sfnt + 4);
        if (tables < 1 || tables > 4096 || !in(b, sfnt + 12, (long)tables * 16))
            return false;
        long table = -1, length = 0;
        for (int i = 0; i < tables; ++i) {
            int p = (int)(sfnt + 12 + 16L*i);
            if (b.getInt(p) == 0x66766172) { // fvar
                if (table >= 0) return false;
                table = uint(b, p + 8);
                length = uint(b, p + 12);
            }
        }
        if (table < 0 || length < 16 || !in(b, table, length)) return false;
        int h = (int)table;
        if (ushort(b, h) != 1 || ushort(b, h+2) != 0) return false;
        int offset = ushort(b, h+4), count = ushort(b, h+8), stride = ushort(b, h+10);
        if (offset < 16 || count < 1 || count > 256 || stride < 20 ||
            (long)offset + (long)count * stride > length) return false;
        for (int j = 0; j < tags.length; ++j) {
            int tag = 0;
            for (int k = 0; k < 4; ++k) tag = (tag << 8) | tags[j].charAt(k);
            boolean found = false;
            for (int i = 0; i < count; ++i) {
                int p = (int)(table + offset + (long)i * stride);
                if (b.getInt(p) != tag) continue;
                double min = b.getInt(p+4) / 65536d;
                double def = b.getInt(p+8) / 65536d;
                double max = b.getInt(p+12) / 65536d;
                if (found || min > def || def > max || values[j] < min || values[j] > max)
                    return false;
                found = true;
            }
            if (!found) return false;
        }
        return true;
    }

    private static boolean in(ByteBuffer b, long offset, long length) {
        return offset >= 0 && length >= 0 && offset <= b.limit() && length <= b.limit() - offset;
    }
    private static long uint(ByteBuffer b, int offset) {
        return Integer.toUnsignedLong(b.getInt(offset));
    }
    private static int ushort(ByteBuffer b, int offset) {
        return Short.toUnsignedInt(b.getShort(offset));
    }

    static boolean validCoordinate(float v) {
        return Float.isFinite(v) && Math.abs(v) <= (1 << 24);
    }

    // Canonical effective font axes supplement Android Font.equals for
    // the per-provider face identity. Same font with different coordinates
    // must never alias glyph masks; ordering does not change identity.
    static String axisIdentity(String[] tags, float[] values) {
        if (tags.length != values.length) throw new IllegalArgumentException("native axes");
        String[] parts = new String[tags.length];
        for (int i = 0; i < tags.length; ++i) {
            if (!Float.isFinite(values[i])) throw new IllegalArgumentException("native axis value");
            float v = values[i] == 0f ? 0f : values[i];
            parts[i] = tags[i] + "=" + Integer.toHexString(Float.floatToIntBits(v));
        }
        Arrays.sort(parts);
        return String.join(",", parts);
    }
}
