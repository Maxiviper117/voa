package io.voa.fontprobe;

import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.RectF;
import android.graphics.Typeface;
import android.graphics.fonts.Font;
import android.graphics.fonts.FontFamily;
import android.graphics.fonts.FontStyle;
import java.util.Map;
import java.util.HashSet;
import android.graphics.fonts.FontVariationAxis;
import android.os.Build;
import android.text.Layout;
import android.text.StaticLayout;
import android.text.TextDirectionHeuristics;
import android.text.TextPaint;
import android.text.TextShaper;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.IdentityHashMap;
import java.util.LinkedHashMap;

// Invoked only on the attached render thread. Platform APIs shape and raster
// glyphs; the Go ownraster compositor paints the actual window.
public final class GlyphProvider {
    private final ArrayList<Font> fonts = new ArrayList<>();
    private final ArrayList<Boolean> colorFaces = new ArrayList<>();
    private final HashMap<FaceKey, Integer> ids = new HashMap<>();

    private Map<String, FontFamily> bundled = Map.of();
    private boolean registered;
    // Native API29+; invoked before the Go actor starts on this owner.
    void registerFonts(byte[] wire) throws Exception {
        if (registered || !fonts.isEmpty()) throw new IllegalStateException("app fonts already initialized");
        Map<String,FontFamily> staged = BundledFonts.decode(wire, (name, faces, indexes) -> {
            FontFamily.Builder family = null;
            HashSet<FontStyle> styles = new HashSet<>();
            for (int i=0;i<faces.length;i++) {
                Font face = new Font.Builder(faces[i]).setTtcIndex(indexes[i]).build();
                if (!styles.add(face.getStyle())) throw new IllegalArgumentException("duplicate font style in " + name);
                if (family == null) family = new FontFamily.Builder(face);
                else family.addFont(face);
            }
            return family.build();
        });
        bundled = staged;
        registered = true;
    }

    private static final class NativeAxes {
        final String[] tags;
        final float[] values;
        NativeAxes(Font font) {
            FontVariationAxis[] axes = font.getAxes();
            int n = axes == null ? 0 : axes.length;
            if (n > 256) throw new IllegalArgumentException("too many native axes");
            tags = new String[n];
            values = new float[n];
            for (int i = 0; i < n; ++i) {
                tags[i] = axes[i].getTag();
                values[i] = axes[i].getStyleValue();
            }
        }
    }

    private static final class FaceKey {
        final Font font;
        final String axes;
        final int ttc, weight, slant;
        FaceKey(Font font, NativeAxes nativeAxes) {
            this.font = font;
            axes = FontRequest.axisIdentity(nativeAxes.tags, nativeAxes.values);
            ttc = font.getTtcIndex();
            weight = font.getStyle().getWeight();
            slant = font.getStyle().getSlant();
        }
        @Override public boolean equals(Object obj) {
            if (!(obj instanceof FaceKey)) return false;
            FaceKey other = (FaceKey)obj;
            return font.equals(other.font) && axes.equals(other.axes) &&
                ttc == other.ttc && weight == other.weight && slant == other.slant;
        }
        @Override public int hashCode() {
            int h = 31 * font.hashCode() + axes.hashCode();
            h = 31 * h + ttc;
            h = 31 * h + weight;
            return 31 * h + slant;
        }
    }

    // Stage new identities per run and only publish after every native
    // face and the complete payload validate. An invalid fallback or axis
    // request must not consume the permanent native identity budget.
    private final class FaceAdmission {
        final FontRequest request;
        final IdentityHashMap<Font, Integer> observed = new IdentityHashMap<>();
        final LinkedHashMap<FaceKey, Integer> pending = new LinkedHashMap<>();
        FaceAdmission(FontRequest request) { this.request = request; }

        void verify(Font font) {
            NativeAxes nativeAxes = new NativeAxes(font);
            if (!request.matches(nativeAxes.tags, nativeAxes.values) ||
                (request.tags.length != 0 && !request.supports(font.getBuffer(), font.getTtcIndex())))
                throw new AxisRejected("native face does not have the requested axes");
        }

        int identity(Font font) {
            Integer prior = observed.get(font);
            if (prior != null) return prior;
            NativeAxes nativeAxes = new NativeAxes(font);
            // Fail the entire run when an actual fallback cannot prove
            // the full explicit requested axis vector.
            if (!request.matches(nativeAxes.tags, nativeAxes.values) ||
                (request.tags.length != 0 && !request.supports(font.getBuffer(), font.getTtcIndex())))
                throw new AxisRejected("native face does not have the requested axes");
            FaceKey key = new FaceKey(font, nativeAxes);
            Integer id = ids.get(key);
            if (id == null) id = pending.get(key);
            if (id == null) {
                if (fonts.size() + pending.size() >= 4096)
                    throw new IllegalStateException("font identities exhausted");
                id = fonts.size() + pending.size() + 1;
                if (ColorGlyph.capable(font.getBuffer(),font.getTtcIndex())) id |= ColorGlyph.FLAG;
                pending.put(key, id);
            }
            observed.put(font, id);
            return id;
        }

        void commit() {
            for (FaceKey key : pending.keySet()) {
                fonts.add(key.font);
                colorFaces.add((pending.get(key) & ColorGlyph.FLAG) != 0);
                ids.put(key, pending.get(key));
            }
        }
    }

    // API 34 is the first public exact system-family name query. Avoid an
    // unguarded call on the API31+ host and never accept Android's silent
    // unknown-name default fallback for an explicit named family.
    private static final class Api34 {
        static Typeface exact(String name, int style) {
            Typeface face = Typeface.create(name, style);
            if (!name.equals(face.getSystemFontFamilyName()))
                throw new IllegalArgumentException("unverified Android system font family");
            return face;
        }
    }

    private Typeface chooseFont(FontRequest request, boolean bold, boolean mono) {
        int style = bold ? Typeface.BOLD : Typeface.NORMAL;
        if (request.family.startsWith("app:")) {
            FontFamily family = bundled.get(request.family);
            if (family == null) throw new IllegalArgumentException("unregistered app font family");
            return new Typeface.CustomFallbackBuilder(family)
                .setSystemFallback("sans-serif")
                .setStyle(new FontStyle(bold ? 700 : 400, FontStyle.FONT_SLANT_UPRIGHT)).build();
        }
        switch (request.family) {
            case "": return Typeface.create(mono ? Typeface.MONOSPACE : Typeface.DEFAULT, style);
            case "sans-serif": return Typeface.create(Typeface.SANS_SERIF, style);
            case "serif": return Typeface.create(Typeface.SERIF, style);
            case "monospace": return Typeface.create(Typeface.MONOSPACE, style);
            default:
                if (Build.VERSION.SDK_INT < 34)
                    throw new IllegalArgumentException("named Android system fonts require API 34");
                return Api34.exact(request.family, style);
        }
    }

    private TextPaint paint(float size, boolean bold, boolean mono, FontRequest request) {
        TextPaint p = new TextPaint(Paint.ANTI_ALIAS_FLAG | Paint.SUBPIXEL_TEXT_FLAG);
        p.setTextSize(size);
        p.setTypeface(chooseFont(request, bold, mono));
        if (request.tags.length != 0) {
            FontVariationAxis[] axes = new FontVariationAxis[request.tags.length];
            for (int i = 0; i < axes.length; ++i)
                axes[i] = new FontVariationAxis(request.tags[i], request.values[i]);
            if (!p.setFontVariationSettings(FontVariationAxis.toFontVariationSettings(axes)))
                throw new AxisRejected("Android font variation settings rejected");
        }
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
    private static final class AxisRejected extends IllegalArgumentException {
        AxisRejected(String message) { super(message); }
    }

    // A single reserved status byte cannot be mistaken for a valid run.
    // Other exceptions continue to cross JNI as fatal native failures.
    byte[] shape(String text, float size, boolean bold, boolean mono, String family, String axes) {
        try { return shapeStrict(text, size, bold, mono, family, axes); }
        catch (AxisRejected rejected) { return new byte[]{(byte)0xA1}; }
    }

    private byte[] shapeStrict(String text, float size, boolean bold, boolean mono, String family, String axes) {
        if (text.length() > 4096 || !(size >= 1 && size <= 1024))
            throw new IllegalArgumentException("shaping request");
        FontRequest request = new FontRequest(family, axes);
        TextPaint p = paint(size, bold, mono, request);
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
        FaceAdmission admission = new FaceAdmission(request);
        float[] metrics = {-p.ascent(), p.descent()};
        TextShaper.shapeText(text, 0, text.length(),
            rtl ? TextDirectionHeuristics.RTL : TextDirectionHeuristics.LTR, p,
            (start, count, run, runPaint) -> {
                metrics[0] = Math.max(metrics[0], -run.getAscent());
                metrics[1] = Math.max(metrics[1], run.getDescent());
                for (int i = 0; i < run.glyphCount(); ++i) {
                    if (glyphs.size() >= 16384) throw new IllegalStateException("too many glyphs");
                    glyphs.add(new Glyph(admission.identity(run.getFont(i)), run.getGlyphId(i),
                        run.getGlyphX(i) + (rtl ? advance : 0), run.getGlyphY(i)));
                }
            });
        if (glyphs.isEmpty() && request.tags.length != 0) {
            // Empty text has no face to inspect. Use a one-glyph native
            // probe with identical paint to avoid accepting unverified axes.
            final boolean[] verified = {false};
            TextShaper.shapeText("M", 0, 1, TextDirectionHeuristics.LTR, p,
                (start, count, run, runPaint) -> {
                    for (int i = 0; i < run.glyphCount(); ++i) {
                        admission.verify(run.getFont(i));
                        verified[0] = true;
                    }
                });
            if (!verified[0]) throw new AxisRejected("font axes could not be verified");
        }
        if (!FontRequest.validCoordinate(advance) || advance < 0 ||
            !FontRequest.validCoordinate(metrics[0]) || metrics[0] < 0 ||
            !FontRequest.validCoordinate(metrics[1]) || metrics[1] < 0)
            throw new IllegalArgumentException("native font metrics");
        int carets = text.codePointCount(0, text.length()) + 1;
        ByteBuffer b = ByteBuffer.allocate(20 + glyphs.size()*16 + carets*12)
            .order(ByteOrder.LITTLE_ENDIAN);
        b.putFloat(advance).putFloat(metrics[0]).putFloat(metrics[1])
            .putInt(glyphs.size()).putInt(carets);
        for (Glyph g : glyphs) {
            if (g.id < 0 || !FontRequest.validCoordinate(g.x) || !FontRequest.validCoordinate(g.y))
                throw new IllegalArgumentException("native glyph positions");
            b.putInt(g.face).putInt(g.id).putFloat(g.x).putFloat(g.y);
        }
        for (int offset = 0;;) {
            float primary = layout.getPrimaryHorizontal(offset) - left;
            float secondary = layout.getSecondaryHorizontal(offset) - left;
            if (!FontRequest.validCoordinate(primary) || !FontRequest.validCoordinate(secondary))
                throw new IllegalArgumentException("native caret positions");
            b.putInt(offset).putFloat(primary).putFloat(secondary);
            if (offset == text.length()) break;
            offset += Character.charCount(text.codePointAt(offset));
        }
        admission.commit();
        return b.array();
    }

    byte[] mask(int face, int glyph, float size, int phase, int foreground) {
        boolean color = (face & ColorGlyph.FLAG) != 0;
        face &= ~ColorGlyph.FLAG;
        if (face < 1 || face > fonts.size() || glyph < 0 ||
            color != colorFaces.get(face-1) || foreground < 0 || foreground > 0xffffff ||
            (!color && foreground != 0) ||
            !(size >= 1 && size <= 1024) || phase < 0 || phase > 3)
            throw new IllegalArgumentException("glyph identity");
        Font font = fonts.get(face - 1);
        TextPaint p = new TextPaint(Paint.ANTI_ALIAS_FLAG | Paint.SUBPIXEL_TEXT_FLAG);
        p.setTextSize(size);
        p.setTypeface(Typeface.DEFAULT);
        if (color) p.setColor(0xff000000 | foreground);
        RectF bounds = new RectF();
        font.getGlyphBounds(glyph, p, bounds);
        float offset = phase / 4f;
        int left = (int)Math.floor(bounds.left + offset) - 2;
        int top = (int)Math.floor(bounds.top) - 2;
        int w = (int)Math.ceil(bounds.right + offset) + 2 - left;
        int h = (int)Math.ceil(bounds.bottom) + 2 - top;
        if (bounds.isEmpty()) return ByteBuffer.allocate(16).order(ByteOrder.LITTLE_ENDIAN).putInt(color ? ColorGlyph.FLAG : 0).array();
        if (w < 1 || h < 1 || w > 16384 || h > 16384 || (long)w*h > (color ? 8L : 32L)*1024*1024)
            throw new IllegalArgumentException("glyph bounds");
        Bitmap bitmap = Bitmap.createBitmap(w, h, color ? Bitmap.Config.ARGB_8888 : Bitmap.Config.ALPHA_8);
        try {
            bitmap.eraseColor(0);
            Canvas c = new Canvas(bitmap);
            // ONLY one font glyph into a coverage mask, never a UI canvas.
            c.drawGlyphs(new int[]{glyph}, 0, new float[]{offset-left, -top}, 0, 1, font, p);
            if (color && (!bitmap.isPremultiplied() || bitmap.getConfig() != Bitmap.Config.ARGB_8888))
                throw new IllegalStateException("color glyph bitmap format");
            int stride = bitmap.getRowBytes();
            if ((long)stride*h > 64L*1024*1024) throw new IllegalStateException("glyph stride");
            ByteBuffer padded = ByteBuffer.allocate(stride*h).order(ByteOrder.nativeOrder());
            bitmap.copyPixelsToBuffer(padded);
            int bpp = color ? 4 : 1;
            if (stride < w*bpp) throw new IllegalStateException("glyph row bytes");
            ByteBuffer result = ByteBuffer.allocate(16+w*h*bpp).order(ByteOrder.LITTLE_ENDIAN);
            result.putInt(w | (color ? ColorGlyph.FLAG : 0)).putInt(h).putInt(left).putInt(top);
            for (int y = 0; y < h; ++y) {
                if (!color) result.put(padded.array(), y*stride, w);
                else for (int x=0;x<w;x++) result.putInt(ColorGlyph.argb(padded.getInt(y*stride+x*4)));
            }
            return result.array();
        } finally {
            bitmap.recycle();
        }
    }
}
