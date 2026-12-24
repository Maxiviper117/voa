//go:build linux || (windows && amd64)

package platform

/*
#cgo linux LDFLAGS: -lpango-1.0 -lpangocairo-1.0
#cgo windows LDFLAGS: -lpango-1.0 -lpangocairo-1.0
#include "native.h"

// Only itemization/shaping: no Pango rendering or UI widget is used.
// These public Pango ABI structures are stable (Pango >= 1.50).
typedef struct _PangoFontMap PangoFontMap;
typedef struct _PangoContext PangoContext;
typedef struct _PangoFont PangoFont;
typedef struct _PangoFontDescription PangoFontDescription;
typedef struct _PangoLayout PangoLayout;
typedef struct _PangoLayoutIter PangoLayoutIter;
typedef struct {int x,y,width,height;} PangoRectangle;
typedef struct {
 void *shape_engine,*lang_engine;
 PangoFont *font;
 uint8_t level,gravity,flags,script;
 void *language,*extra_attrs;
} PangoAnalysis;
typedef struct {int offset,length,num_chars; PangoAnalysis analysis;} PangoItem;
typedef struct {int width,x_offset,y_offset;} PangoGlyphGeometry;
typedef struct {uint32_t glyph;PangoGlyphGeometry geometry;unsigned int attr;} PangoGlyphInfo;
typedef struct {int num_glyphs;PangoGlyphInfo *glyphs;int *log_clusters;int space;} PangoGlyphString;
typedef struct {PangoItem *item;PangoGlyphString *glyphs;int y_offset,start_x_offset,end_x_offset;} PangoGlyphItem;

PangoFontMap* pango_cairo_font_map_new_for_font_type(int);
PangoContext* pango_font_map_create_context(PangoFontMap*);
void pango_cairo_context_set_font_options(PangoContext*,const cairo_font_options_t*);
void pango_context_set_round_glyph_positions(PangoContext*,int);
PangoLayout* pango_layout_new(PangoContext*);
PangoContext* pango_layout_get_context(PangoLayout*);
PangoFont* pango_context_load_font(PangoContext*,const PangoFontDescription*);
PangoFontDescription* pango_font_description_new(void);
void pango_font_description_set_family(PangoFontDescription*,const char*);
void pango_font_description_set_weight(PangoFontDescription*,int);
void pango_font_description_set_absolute_size(PangoFontDescription*,double);
void pango_font_description_set_variations(PangoFontDescription*,const char*);
void pango_font_description_free(PangoFontDescription*);
void pango_layout_set_font_description(PangoLayout*,const PangoFontDescription*);
void pango_layout_set_text(PangoLayout*,const char*,int);
void pango_layout_set_single_paragraph_mode(PangoLayout*,int);
void pango_layout_get_size(PangoLayout*,int*,int*);
void pango_layout_get_extents(PangoLayout*,PangoRectangle*,PangoRectangle*);
int pango_layout_get_baseline(PangoLayout*);
PangoLayoutIter* pango_layout_get_iter(PangoLayout*);
PangoGlyphItem* pango_layout_iter_get_run_readonly(PangoLayoutIter*);
void pango_layout_iter_get_run_extents(PangoLayoutIter*,PangoRectangle*,PangoRectangle*);
int pango_layout_iter_get_run_baseline(PangoLayoutIter*);
int pango_layout_iter_next_run(PangoLayoutIter*);
void pango_layout_iter_free(PangoLayoutIter*);
void pango_layout_get_cursor_pos(PangoLayout*,int,PangoRectangle*,PangoRectangle*);
cairo_scaled_font_t* pango_cairo_font_get_scaled_font(PangoFont*);

static PangoLayout* complex_text_layout(void){
 PangoFontMap *map=pango_cairo_font_map_new_for_font_type(1); // Cairo FT
 if(!map)return NULL;
 PangoContext *context=pango_font_map_create_context(map);
 g_object_unref(map);
 if(!context)return NULL;
 cairo_font_options_t *options=text_font_options();
 pango_cairo_context_set_font_options(context,options);
 cairo_font_options_destroy(options);
 pango_context_set_round_glyph_positions(context,0);
 PangoLayout *layout=pango_layout_new(context);
 g_object_unref(context);
 if(layout)pango_layout_set_single_paragraph_mode(layout,1);
 return layout;
}

static PangoFontDescription* complex_font_description(double size,bool mono,bool bold,const char *custom_family,const char *variations){
 PangoFontDescription *d=pango_font_description_new();
 #ifdef _WIN32
 const char *family=mono?"Consolas":"Segoe UI";
 #else
 const char *family=mono?"DejaVu Sans Mono":"DejaVu Sans";
 #endif
 pango_font_description_set_family(d,custom_family&&*custom_family?custom_family:family);
 pango_font_description_set_absolute_size(d,size*1024.);
 pango_font_description_set_weight(d,bold?700:400);
 if(variations&&*variations)pango_font_description_set_variations(d,variations);
 return d;
}
static void configure_complex_text(PangoLayout*l,double size,bool mono,bool bold,const char *custom_family,const char *variations,const char *text,int n){
 PangoFontDescription *d=complex_font_description(size,mono,bold,custom_family,variations);
 pango_layout_set_font_description(l,d);
 pango_font_description_free(d);
 pango_layout_set_text(l,text,n);
}

// HarfBuzz axis info for the actual selected Cairo FT face, not a family-name
// heuristic or global metadata table.
typedef struct hb_face_t hb_face_t;
hb_face_t* hb_font_get_face(hb_font_t*);
typedef struct {unsigned int axis_index;uint32_t tag,name_id,flags;float min_value,default_value,max_value;unsigned int reserved;} VoaAxisInfo;
int hb_ot_var_find_axis_info(hb_face_t*,uint32_t,VoaAxisInfo*);
static int optical_axis(PangoLayout*l,double size,bool mono,bool bold,const char*family,const char*variations,VoaAxisInfo*out){
 PangoFontDescription *d=complex_font_description(size,mono,bold,family,variations);
 PangoFont *font=pango_context_load_font(pango_layout_get_context(l),d);
 pango_font_description_free(d);
 if(!font)return 0;
 cairo_scaled_font_t *sf=pango_cairo_font_get_scaled_font(font);
 if(!sf){g_object_unref(font);return 0;}
 void *face=cairo_ft_scaled_font_lock_face(sf);
 if(!face){g_object_unref(font);return 0;}
 hb_font_t *hb=hb_ft_font_create_referenced(face);
 int found=hb?hb_ot_var_find_axis_info(hb_font_get_face(hb),0x6f70737aU,out):0;
 if(hb)hb_font_destroy(hb);
 cairo_ft_scaled_font_unlock_face(sf);
 g_object_unref(font);
 return found;
}
*/
import "C"

import (
	"fmt"
	"github.com/Maxiviper117/voa/style"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

// Shaped font identities are stable for the lifetime of the owning renderer.
// Keeping a reference also makes the cache safe across Pango layout updates.
type complexTextShaper struct {
	layout      *C.PangoLayout
	faceIDs     map[*C.cairo_scaled_font_t]uint32
	faces       []*C.cairo_scaled_font_t
	last        fontRunKey
	valid       bool
	opticalAxes map[fontKey]opticalAxisRange
}

func (c *complexTextShaper) close() {
	if c.layout != nil {
		C.g_object_unref(unsafe.Pointer(c.layout))
		c.layout = nil
	}
	for _, f := range c.faces {
		C.cairo_scaled_font_destroy(f)
	}
	c.faces = nil
	clear(c.faceIDs)
	clear(c.opticalAxes)
}

// Existing atlas commands can retain these identities. Never evict a live
// face or reuse its ID under existing glyph masks.
const maxComplexFontFaces = 512

func (c *complexTextShaper) faceID(sf *C.cairo_scaled_font_t) uint32 {
	if sf == nil {
		return 0
	}
	if id, ok := c.faceIDs[sf]; ok {
		return id
	}
	if len(c.faces) >= maxComplexFontFaces {
		return 0
	}
	if c.faceIDs == nil {
		c.faceIDs = make(map[*C.cairo_scaled_font_t]uint32)
	}
	c.faces = append(c.faces, C.cairo_scaled_font_reference(sf))
	id := uint32(len(c.faces))
	c.faceIDs[sf] = id
	return id
}
func (a *AtlasRenderer) fontForGlyph(k fontKey, face uint32) *C.cairo_scaled_font_t {
	if face == 0 {
		return a.font(k)
	}
	return a.complexText.faces[face-1]
}

func fontKeyFor(s style.Style) fontKey {
	return fontKey{size: s.Size, bold: s.Bold, mono: s.Mono, family: s.FontFamily, variations: s.FontVariations}
}
func (k fontKey) complexFont() bool {
	return k.family != "" || k.variations != "" || k.size != math.Trunc(k.size)
}

// Keep the hot single-font Latin/Greek/Cyrillic case in HarfBuzz. Other
// scripts, bidi controls, or missing glyphs are itemized into visual runs.
func needsComplexText(text string) bool {
	for _, r := range text {
		if r < 128 {
			continue
		}
		if unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic, unicode.Mn, unicode.Mc) && r < 0x590 {
			continue
		}
		if r >= 0x2000 && r <= 0x206f {
			if r == 0x200e || r == 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
				return true
			}
			continue
		}
		if r == 0xa0 || (r >= 0xa1 && r <= 0xbf) || (r >= 0x20a0 && r <= 0x20cf) || r >= 0x2150 && r <= 0x218f || r >= 0xfb00 && r <= 0xfb06 {
			continue
		}
		return true
	}
	return false
}

type opticalAxisRange struct {
	supported             bool
	min, defaultSize, max float64
}

// Explicitly supplied opsz wins. Only the actual selected custom face's
// registered optical axis allows automatic optical sizing, so static fonts
// and the normal ASCII path are unchanged. Text zoom and output DPI are
// independent from the intended design size in typographic points.
func (a *AtlasRenderer) resolveOpticalAt(k fontKey, points float64) (fontKey, opticalAxisRange, error) {
	if k.family == "" {
		return k, opticalAxisRange{}, nil
	}
	for _, setting := range strings.Split(k.variations, ",") {
		tag, _, ok := strings.Cut(setting, "=")
		if ok && strings.TrimSpace(tag) == "opsz" {
			return k, opticalAxisRange{}, nil
		}
	}
	if points <= 0 || math.IsNaN(points) || math.IsInf(points, 0) {
		return k, opticalAxisRange{}, fmt.Errorf("invalid intended optical point size")
	}
	c := &a.complexText
	if c.layout == nil {
		c.layout = C.complex_text_layout()
		if c.layout == nil {
			return k, opticalAxisRange{}, fmt.Errorf("unable to create optical font context")
		}
	}
	axis, ok := c.opticalAxes[k]
	if !ok {
		family := C.CString(k.family)
		defer C.free(unsafe.Pointer(family))
		var variations *C.char
		if k.variations != "" {
			variations = C.CString(k.variations)
			defer C.free(unsafe.Pointer(variations))
		}
		var info C.VoaAxisInfo
		if C.optical_axis(c.layout, C.double(k.size), C.bool(k.mono), C.bool(k.bold), family, variations, &info) != 0 {
			axis = opticalAxisRange{supported: true, min: float64(info.min_value), defaultSize: float64(info.default_value), max: float64(info.max_value)}
		}
		if c.opticalAxes == nil {
			c.opticalAxes = make(map[fontKey]opticalAxisRange)
		}
		if len(c.opticalAxes) >= 128 {
			clear(c.opticalAxes)
		}
		c.opticalAxes[k] = axis
	}
	if !axis.supported {
		return k, axis, nil
	}
	value := min(max(points, axis.min), axis.max)
	parts := []string{"opsz=" + strconv.FormatFloat(value, 'g', -1, 64)}
	if k.variations != "" {
		parts = append(parts, strings.Split(k.variations, ",")...)
	}
	slices.Sort(parts)
	k.variations = strings.Join(parts, ",")
	return k, axis, nil
}

func (a *AtlasRenderer) opticalFontKey(k fontKey) (fontKey, error) {
	if k.family == "" {
		return k, nil
	}
	scale := a.w.Metrics().Scale
	if scale <= 0 {
		scale = 1
	}
	resolved, _, err := a.resolveOpticalAt(k, k.size/scale*.75)
	return resolved, err
}

func (a *AtlasRenderer) shapeComplex(k fontKey, text string) (glyphRun, error) {
	c := &a.complexText
	if c.layout == nil {
		c.layout = C.complex_text_layout()
		if c.layout == nil {
			return glyphRun{}, fmt.Errorf("unable to create complex text layout")
		}
	}
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "\uFFFD")
	}
	if len(text) > 1<<30 {
		return glyphRun{}, fmt.Errorf("text exceeds supported length")
	}
	c.configure(k, text)
	var w, h C.int
	C.pango_layout_get_size(c.layout, &w, &h)
	baseline := float64(C.pango_layout_get_baseline(c.layout)) / 1024
	var ink C.PangoRectangle
	C.pango_layout_get_extents(c.layout, &ink, nil)
	extra := max(0., max(-float64(ink.y), float64(ink.y+ink.height-h))) / 1024
	out := glyphRun{width: float64(w) / 1024, height: float64(h)/1024 + 2*extra, baselineOffset: baseline - float64(h)/2048, complex: true, resolvedFont: k}
	iter := C.pango_layout_get_iter(c.layout)
	if iter == nil {
		return glyphRun{}, fmt.Errorf("complex text iterator failed")
	}
	defer C.pango_layout_iter_free(iter)
	for {
		item := C.pango_layout_iter_get_run_readonly(iter)
		if item != nil && item.item != nil && item.glyphs != nil {
			sf := C.pango_cairo_font_get_scaled_font(item.item.analysis.font)
			if sf == nil {
				return glyphRun{}, fmt.Errorf("complex run has no Cairo font")
			}
			face := c.faceID(sf)
			if face == 0 {
				return glyphRun{}, fmt.Errorf("complex font instance cache full; renderer recreation required")
			}
			var logical C.PangoRectangle
			C.pango_layout_iter_get_run_extents(iter, nil, &logical)
			px := float64(logical.x+item.start_x_offset) / 1024
			py := float64(C.pango_layout_iter_get_run_baseline(iter))/1024 - baseline
			gs := item.glyphs
			glyphs := unsafe.Slice(gs.glyphs, int(gs.num_glyphs))
			clusters := unsafe.Slice(gs.log_clusters, int(gs.num_glyphs))
			for i, g := range glyphs {
				id := uint32(g.glyph)
				if id != 0x0fffffff { // Pango empty glyph; no mask.
					if id&(1<<28) != 0 {
						id = 0
					} // visible .notdef, no bogus FT glyph ID
					out.glyphs = append(out.glyphs, glyphItem{id: id, x: px + float64(g.geometry.x_offset)/1024, y: py + float64(g.geometry.y_offset)/1024, face: face, cluster: int(item.item.offset) + int(clusters[i]), advance: float64(g.geometry.width) / 1024})
				}
				px += float64(g.geometry.width) / 1024
			}
		}
		if C.pango_layout_iter_next_run(iter) == 0 {
			break
		}
	}

	return out, nil
}

// Keep the native layout only for the current run, avoiding per-character
// cursor queries for labels or large non-editable content.
func (c *complexTextShaper) configure(k fontKey, text string) {
	key := fontRunKey{k, text}
	if c.valid && c.last == key {
		return
	}
	str := C.CString(text)
	defer C.free(unsafe.Pointer(str))
	var family, variations *C.char
	if k.family != "" {
		family = C.CString(k.family)
		defer C.free(unsafe.Pointer(family))
	}
	if k.variations != "" {
		variations = C.CString(k.variations)
		defer C.free(unsafe.Pointer(variations))
	}
	C.configure_complex_text(c.layout, C.double(k.size), C.bool(k.mono), C.bool(k.bold), family, variations, str, C.int(len(text)))
	if len(text) <= maxCachedRunBytes {
		c.last = key
		c.valid = true
	} else {
		c.last = fontRunKey{}
		c.valid = false
	}
}

func (a *AtlasRenderer) glyphCaretX(k fontKey, text string, r glyphRun, caret int) float64 {
	if !r.complex {
		return r.caretX(text, caret)
	}
	k = r.resolvedFont
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "\uFFFD")
	}
	a.complexText.configure(k, text)
	var index int
	for i := 0; i < caret && index < len(text); i++ {
		_, n := utf8.DecodeRuneInString(text[index:])
		index += n
	}
	var pos C.PangoRectangle
	C.pango_layout_get_cursor_pos(a.complexText.layout, C.int(index), &pos, nil)
	return float64(pos.x) / 1024
}

// Use four horizontal raster phases instead of independently rounding glyphs
// or resampling integer masks. Baselines remain pixel-aligned vertically.
func textPixelClip(b Rect) image.Rectangle {
	// Exact pixel-center ownership: prevent fractional clip edges from
	// modifying the sampling coordinates of an already phase-rasterized glyph.
	return image.Rect(int(math.Ceil(b.X-.5)), int(math.Ceil(b.Y-.5)), int(math.Ceil(b.X+b.W-.5)), int(math.Ceil(b.Y+b.H-.5)))
}

func glyphPosition(k fontKey, g glyphItem, x, baseline float64) (atlasKey, int, int) {
	px := x + g.x
	q := math.Floor(px*4+.5) / 4
	ix := int(math.Floor(q))
	phase := uint8(math.Round((q - float64(ix)) * 4))
	if k.mono { // Stable grid cells for terminal/number columns.
		ix = int(math.Floor(px + .5))
		phase = 0
	}
	return atlasKey{kind: "glyph", size: k.size, bold: k.bold, mono: k.mono, glyph: g.id, face: g.face, phase: phase}, ix, int(math.Floor(baseline + g.y + .5))
}

// Cursor positions come from the complete shaped run, including kerning and
// ligatures. Interpolate logical character stops inside simple ligature clusters.
func (r glyphRun) caretX(text string, caret int) float64 {

	if caret <= 0 || len(text) == 0 {
		return 0
	}
	count := utf8.RuneCountInString(text)
	if caret >= count {
		return r.width
	}
	byteOffset := 0
	for i := 0; i < caret; i++ {
		_, n := utf8.DecodeRuneInString(text[byteOffset:])
		byteOffset += n
	}
	pen := 0.
	for i := 0; i < len(r.glyphs); {
		g := r.glyphs[i]
		if g.cluster >= byteOffset {
			return pen
		}
		j := i + 1
		advance := g.advance
		for j < len(r.glyphs) && r.glyphs[j].cluster == g.cluster {
			advance += r.glyphs[j].advance
			j++
		}
		next := len(text)
		if j < len(r.glyphs) {
			next = r.glyphs[j].cluster
		}
		if byteOffset < next {
			n := utf8.RuneCountInString(text[g.cluster:next])
			pos := utf8.RuneCountInString(text[g.cluster:byteOffset])
			if n > 0 {
				return pen + advance*float64(pos)/float64(n)
			}
		}
		pen += advance
		i = j
	}

	return r.width
}
