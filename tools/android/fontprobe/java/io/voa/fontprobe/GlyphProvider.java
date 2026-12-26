package io.voa.fontprobe;

import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.RectF;
import android.graphics.Typeface;
import android.graphics.fonts.Font;
import android.text.Layout;
import android.text.StaticLayout;
import android.text.TextDirectionHeuristics;
import android.text.TextPaint;
import android.text.TextShaper;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.ArrayList;
import java.util.HashMap;

// Invoked only on the attached render thread. Platform APIs shape and raster
// glyphs; the Go ownraster compositor paints the actual window.
public final class GlyphProvider {
    private final ArrayList<Font> fonts = new ArrayList<>();
    private final HashMap<Font, Integer> ids = new HashMap<>();

    private int identity(Font font) {
        Integer found = ids.get(font);
        if (found != null) return found;
        if (fonts.size() >= 4096) throw new IllegalStateException("font identities exhausted");
        fonts.add(font);
        int id = fonts.size();
        ids.put(font, id);
        return id;
    }

    private static TextPaint paint(float size, boolean bold, boolean mono) {
        TextPaint p = new TextPaint(Paint.ANTI_ALIAS_FLAG | Paint.SUBPIXEL_TEXT_FLAG);
        p.setTextSize(size);
        p.setTypeface(Typeface.create(mono ? Typeface.MONOSPACE : Typeface.DEFAULT,
                                      bold ? Typeface.BOLD : Typeface.NORMAL));
        return p;
    }

    private static final class Glyph {
        int face, id;
        float x, y;
        Glyph(int face, int id, float x, float y) {
            this.face = face; this.id = id; this.x = x; this.y = y;
        }
    }

    // TextShaper and StaticLayout both use the same paint and paragraph
    // direction; RTL TextShaper coordinates begin at the right line edge.
    byte[] shape(String text, float size, boolean bold, boolean mono) {
        if (text.length() > 4096 || !(size >= 1 && size <= 1024))
            throw new IllegalArgumentException("shaping request");
        TextPaint p = paint(size, bold, mono);
        boolean rtl = TextDirectionHeuristics.FIRSTSTRONG_LTR.isRtl(text, 0, text.length());
        int width = Math.max(1, (int)Math.ceil(Layout.getDesiredWidth(text, p)) + 2);
        StaticLayout layout = StaticLayout.Builder.obtain(text, 0, text.length(), p, width)
            .setAlignment(Layout.Alignment.ALIGN_NORMAL)
            .setTextDirection(rtl ? TextDirectionHeuristics.RTL : TextDirectionHeuristics.LTR)
            .setIncludePad(false).setUseLineSpacingFromFallbacks(true).build();
        if (layout.getLineCount() != 1) throw new IllegalStateException("single-line shaping");
        float advance = layout.getLineWidth(0);
        // getLineLeft excludes trailing whitespace in RTL paragraphs; the
        // origin must include the complete advance, just like TextShaper.
        float left = rtl ? layout.getLineRight(0) - advance : layout.getLineLeft(0);
        ArrayList<Glyph> glyphs = new ArrayList<>();
        float[] metrics = {-p.ascent(), p.descent()};
        TextShaper.shapeText(text, 0, text.length(),
            rtl ? TextDirectionHeuristics.RTL : TextDirectionHeuristics.LTR, p,
            (start, count, run, runPaint) -> {
                metrics[0] = Math.max(metrics[0], -run.getAscent());
                metrics[1] = Math.max(metrics[1], run.getDescent());
                for (int i = 0; i < run.glyphCount(); ++i) {
                    if (glyphs.size() >= 16384) throw new IllegalStateException("too many glyphs");
                    glyphs.add(new Glyph(identity(run.getFont(i)), run.getGlyphId(i),
                        run.getGlyphX(i) + (rtl ? advance : 0), run.getGlyphY(i)));
                }
            });
        int carets = text.codePointCount(0, text.length()) + 1;
        ByteBuffer b = ByteBuffer.allocate(20 + glyphs.size()*16 + carets*12)
            .order(ByteOrder.LITTLE_ENDIAN);
        b.putFloat(advance).putFloat(metrics[0]).putFloat(metrics[1])
            .putInt(glyphs.size()).putInt(carets);
        for (Glyph g : glyphs) b.putInt(g.face).putInt(g.id).putFloat(g.x).putFloat(g.y);
        for (int offset = 0;;) {
            b.putInt(offset).putFloat(layout.getPrimaryHorizontal(offset) - left)
                .putFloat(layout.getSecondaryHorizontal(offset) - left);
            if (offset == text.length()) break;
            offset += Character.charCount(text.codePointAt(offset));
        }
        return b.array();
    }

    byte[] mask(int face, int glyph, float size, int phase) {
        if (face < 1 || face > fonts.size() || glyph < 0 ||
            !(size >= 1 && size <= 1024) || phase < 0 || phase > 3)
            throw new IllegalArgumentException("glyph identity");
        Font font = fonts.get(face - 1);
        TextPaint p = paint(size, false, false);
        RectF bounds = new RectF();
        font.getGlyphBounds(glyph, p, bounds);
        float offset = phase / 4f;
        int left = (int)Math.floor(bounds.left + offset) - 2;
        int top = (int)Math.floor(bounds.top) - 2;
        int w = (int)Math.ceil(bounds.right + offset) + 2 - left;
        int h = (int)Math.ceil(bounds.bottom) + 2 - top;
        if (bounds.isEmpty()) return new byte[16];
        if (w < 1 || h < 1 || w > 16384 || h > 16384 || (long)w*h > 32L*1024*1024)
            throw new IllegalArgumentException("glyph bounds");
        Bitmap bitmap = Bitmap.createBitmap(w, h, Bitmap.Config.ALPHA_8);
        try {
            bitmap.eraseColor(0);
            Canvas c = new Canvas(bitmap);
            // ONLY one font glyph into a coverage mask, never a UI canvas.
            c.drawGlyphs(new int[]{glyph}, 0, new float[]{offset-left, -top}, 0, 1, font, p);
            int stride = bitmap.getRowBytes();
            if ((long)stride*h > 64L*1024*1024) throw new IllegalStateException("glyph stride");
            ByteBuffer padded = ByteBuffer.allocate(stride*h);
            bitmap.copyPixelsToBuffer(padded);
            ByteBuffer result = ByteBuffer.allocate(16+w*h).order(ByteOrder.LITTLE_ENDIAN);
            result.putInt(w).putInt(h).putInt(left).putInt(top);
            for (int y = 0; y < h; ++y) result.put(padded.array(), y*stride, w);
            return result.array();
        } finally {
            bitmap.recycle();
        }
    }
}
