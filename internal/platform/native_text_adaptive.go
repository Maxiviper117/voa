//go:build !android && (linux || (windows && amd64))

package platform

/*
#cgo LDFLAGS: -lfreetype
#include "native.h"

// Public FreeType ABI prefixes used here: FT_FaceRec through glyph,
// FT_GlyphRec, FT_OutlineGlyphRec, FT_BitmapGlyphRec and FT_Bitmap.
// The SDK's FT_Long/FT_Pos are signed C long on both LP64 and LLP64.
// The copied outline is owned by FT_Get_Glyph and never retained.
typedef long VoaFTPos;
typedef struct {VoaFTPos x,y;} VoaFTVector;
typedef struct {VoaFTPos xx,xy,yx,yy;} VoaFTMatrix;
typedef struct {void *data;void (*finalizer)(void*);} VoaFTGeneric;
typedef struct {VoaFTPos xMin,yMin,xMax,yMax;} VoaFTBBox;
typedef struct {
 long num_faces,face_index,face_flags,style_flags,num_glyphs;
 char *family_name,*style_name;
 int num_fixed_sizes;void *available_sizes;
 int num_charmaps;void *charmaps;
 VoaFTGeneric generic;
 VoaFTBBox bbox;
 unsigned short units_per_EM;
 short ascender,descender,height,max_advance_width,max_advance_height,
       underline_position,underline_thickness;
 void *glyph;
} VoaFTFace;
typedef struct {
 unsigned int rows,width;
 int pitch;
 unsigned char *buffer;
 unsigned short num_grays;
 unsigned char pixel_mode,palette_mode;
 void *palette;
} VoaFTBitmap;
typedef struct {
 short n_contours,n_points;
 VoaFTVector *points;
 char *tags;
 short *contours;
 int flags;
} VoaFTOutline;
typedef struct {
 void *library;const void *clazz;
 unsigned int format;
 VoaFTVector advance;
} VoaFTGlyph;
typedef struct {VoaFTGlyph root;VoaFTOutline outline;} VoaFTOutlineGlyph;
typedef struct {VoaFTGlyph root;int left,top;VoaFTBitmap bitmap;} VoaFTBitmapGlyph;

int FT_Load_Glyph(void*,unsigned int,int32_t);
int FT_Get_Glyph(void*,VoaFTGlyph**);
int FT_Glyph_Transform(VoaFTGlyph*,const VoaFTMatrix*,const VoaFTVector*);
int FT_Outline_EmboldenXY(VoaFTOutline*,VoaFTPos,VoaFTPos);
int FT_Glyph_To_Bitmap(VoaFTGlyph**,int,const VoaFTVector*,int);
void FT_Done_Glyph(VoaFTGlyph*);
typedef struct _cairo_font_face VoaCairoFontFace;
int cairo_scaled_font_get_type(cairo_scaled_font_t*);
VoaCairoFontFace* cairo_scaled_font_get_font_face(cairo_scaled_font_t*);
unsigned int cairo_ft_font_face_get_synthesize(VoaCairoFontFace*);
typedef struct {double xx,yx,xy,yy,x0,y0;} VoaCairoMatrix;
void cairo_scaled_font_get_font_matrix(cairo_scaled_font_t*,VoaCairoMatrix*);
void cairo_scaled_font_get_ctm(cairo_scaled_font_t*,VoaCairoMatrix*);

typedef struct {
 unsigned char *coverage;
 int w,h,left,top,status;
 long advance_before,advance_after;
} VoaFTMask;

static VoaFTMask voa_ft_outline_mask(cairo_scaled_font_t *sf,unsigned int id,int phase,int samples,int strength) {
 VoaFTMask m={0};
 // A synthetic Cairo oblique/bold face would not match its underlying FT
 // outline. The ordinary Cairo gray mask is the safe fallback in that case.
 if(cairo_scaled_font_get_type(sf)!=1||cairo_ft_font_face_get_synthesize(cairo_scaled_font_get_font_face(sf))){
  m.status=-12;return m;
 }
 VoaCairoMatrix font,ctm;
 cairo_scaled_font_get_font_matrix(sf,&font);cairo_scaled_font_get_ctm(sf,&ctm);
 if(font.xy!=0||font.yx!=0||ctm.xy!=0||ctm.yx!=0||font.xx<=0||font.yy<=0||ctm.xx<=0||ctm.yy<=0){
  m.status=-13;return m;
 }
 VoaFTFace *face=(VoaFTFace*)cairo_ft_scaled_font_lock_face(sf);
 if(!face){m.status=-1;return m;}
 VoaFTGlyph *g=NULL;
 // Light hinting: keep fractional horizontal stems; suppress embedded bitmap
 // substitutions so the experiment always modifies/samples a true outline.
 int err=FT_Load_Glyph(face,id,(1<<3)|(1<<16));
 if(err){m.status=-2;goto done;}
 err=FT_Get_Glyph(face->glyph,&g);
 if(err||!g){m.status=-3;goto done;}
 if(g->format!=0x6f75746cU){m.status=-4;goto done;} // 'outl'
 m.advance_before=g->advance.x;
 if(strength) {
   err=FT_Outline_EmboldenXY(&((VoaFTOutlineGlyph*)g)->outline,strength,strength);
   if(err){m.status=-5;goto done;}
 }
 // Outline darkening leaves the font's original metrics untouched.
 m.advance_after=g->advance.x;
 // Symmetric compensation for FreeType's expansion bias. LCD is a 3x
 // horizontal sampling transform of the copied (already lightly hinted)
 // outline; no mutation of shared Cairo library LCD filter state.
 VoaFTMatrix matrix={(long)samples<<16,0,0,1L<<16};
 VoaFTVector shift={(phase*16-strength/2)*samples,-strength/2};
 err=FT_Glyph_Transform(g,&matrix,&shift);
 if(err){m.status=-6;goto done;}
 err=FT_Glyph_To_Bitmap(&g,0,NULL,1); // FT_RENDER_MODE_NORMAL
 if(err||!g){m.status=-7;goto done;}
 if(g->format!=0x62697473U){m.status=-8;goto done;} // 'bits'
 VoaFTBitmapGlyph *bitmap=(VoaFTBitmapGlyph*)g;
 VoaFTBitmap b=bitmap->bitmap;
 if(b.width>12288U||b.rows>4096U){m.status=-9;goto done;}
 m.w=(int)b.width;m.h=(int)b.rows;m.left=bitmap->left;m.top=-bitmap->top;
 if(m.w==0||m.h==0)goto done; // spaces / zero-ink glyphs
 if(b.pixel_mode!=2||b.num_grays!=256||!b.buffer||b.pitch<m.w){m.status=-10;goto done;}
 m.coverage=malloc((size_t)m.w*m.h);
 if(!m.coverage){m.status=-11;goto done;}
 for(int y=0;y<m.h;y++){
   // FreeType pitch indicates distance to the next lower row.
   const unsigned char *row=b.buffer+y*b.pitch;
   memcpy(m.coverage+(size_t)y*m.w,row,m.w);
 }
 done:
 if(g)FT_Done_Glyph(g);
 cairo_ft_scaled_font_unlock_face(sf);
 return m;
}
*/
import "C"

import (
	"fmt"
	"image"
	"math"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

// TextPixelOrder describes a *known physical* horizontal panel stripe order.
type TextPixelOrder uint8

// Physical pixel layouts supported by the LCD selector.
const (
	TextPixelUnknown TextPixelOrder = iota
	TextPixelRGB
	TextPixelBGR
)

// TextAA is the native mask format, not a request to colorize a grayscale mask.
type TextAA uint8

// Available native coverage mask formats.
const (
	TextGray TextAA = iota
	TextLCDRGB
	TextLCDBGR
)

// TextAAContext describes the final composition and actual display mapping.
// Its zero value intentionally fails closed to ordinary grayscale coverage.
type TextAAContext struct {
	Order TextPixelOrder
	// LCDRequested is explicit output policy, not inferred from an SDL renderer.
	LCDRequested bool
	// OpaqueFinal means the glyph is painted directly on an opaque final RGB target.
	OpaqueFinal bool
	// AxisAligned, OneToOne, and IntegralPlacement describe post-raster
	// sampling. Authored quarter-pixel glyph phases are already inside masks.
	AxisAligned, OneToOne, IntegralPlacement bool
	// KnownSDRsRGB excludes unknown, wide-gamut or HDR presentation.
	KnownSDRsRGB bool
	// Text must be opaque; non-unit or unknown opacity uses grayscale.
	OpacityKnown bool
	Opacity      float64
}

// SelectTextAA permits channel coverage only when LCD sampling is unambiguous.
func SelectTextAA(c TextAAContext) TextAA {
	if !c.LCDRequested || !c.OpaqueFinal || !c.AxisAligned || !c.OneToOne || !c.IntegralPlacement || !c.KnownSDRsRGB || !c.OpacityKnown || c.Opacity != 1 {
		return TextGray
	}
	switch c.Order {
	case TextPixelRGB:
		return TextLCDRGB
	case TextPixelBGR:
		return TextLCDBGR
	default:
		return TextGray
	}
}

// StemDarkeningStrength is opt-in, small-ppem outline expansion in 26.6px.
// It never changes shaping or automatically darkens every face.
func StemDarkeningStrength(ppem, requested float64) int {
	if math.IsNaN(ppem) || math.IsNaN(requested) || math.IsInf(requested, 0) || ppem < 8 || ppem > 18 || requested <= 0 {
		return 0
	}
	return int(math.Round(min(.25, requested) * 64))
}

type nativeCoverage struct {
	alpha                       []uint8
	w, h, left, top             int
	advanceBefore, advanceAfter int64
}

func (a *AtlasRenderer) rasterOutline(k fontKey, g glyphItem, phase uint8, samples, strength int) (nativeCoverage, error) {
	if phase > 3 || samples != 1 && samples != 3 || strength < 0 || strength > 16 {
		return nativeCoverage{}, fmt.Errorf("invalid native glyph raster parameters")
	}
	sf := a.fontForGlyph(k, g.face)
	if sf == nil {
		return nativeCoverage{}, fmt.Errorf("font unavailable")
	}
	m := C.voa_ft_outline_mask(sf, C.uint(g.id), C.int(phase), C.int(samples), C.int(strength))
	if m.coverage != nil {
		defer C.free(unsafe.Pointer(m.coverage))
	}
	if m.status != 0 {
		return nativeCoverage{}, fmt.Errorf("FreeType outline mask failed: %d", int(m.status))
	}
	out := nativeCoverage{w: int(m.w), h: int(m.h), left: int(m.left), top: int(m.top), advanceBefore: int64(m.advance_before), advanceAfter: int64(m.advance_after)}
	if out.w > 0 && out.h > 0 {
		if m.coverage == nil {
			return nativeCoverage{}, fmt.Errorf("missing native glyph coverage")
		}
		out.alpha = append([]uint8(nil), unsafe.Slice((*uint8)(m.coverage), out.w*out.h)...)
	}
	return out, nil
}

// LCDGlyphMask is an immutable interleaved RGB coverage mask in physical
// device pixels. It must never be uploaded as an ordinary RGBA alpha texture.
type LCDGlyphMask struct {
	Width, Height, Left, Top int
	RGB                      []uint8
	Mode                     TextAA
}

func floorThird(x int) int {
	q := x / 3
	if x < 0 && x%3 != 0 {
		q--
	}
	return q
}

// Color-balanced low pass across 3x horizontal samples. Rounded five-tap
// weights sum to 256; equal-modulo-three sums are 85/86/85.
func filterLCD(raw nativeCoverage, mode TextAA) LCDGlyphMask {
	mask := LCDGlyphMask{Top: raw.top, Mode: mode}
	if raw.w == 0 || raw.h == 0 {
		return mask
	}
	left := floorThird(raw.left - 2)
	right := floorThird(raw.left+raw.w+1) + 1
	mask.Left = left
	mask.Width = right - left
	mask.Height = raw.h
	mask.RGB = make([]uint8, mask.Width*mask.Height*3)
	weights := [5]int{8, 77, 86, 77, 8}
	for y := 0; y < raw.h; y++ {
		for x := 0; x < mask.Width; x++ {
			for c := 0; c < 3; c++ {
				at := 3*(left+x) + c - raw.left
				sum := 0
				for j, w := range weights {
					idx := at + j - 2
					if idx >= 0 && idx < raw.w {
						sum += w * int(raw.alpha[y*raw.w+idx])
					}
				}
				channel := c
				if mode == TextLCDBGR {
					channel = 2 - c
				}
				mask.RGB[(y*mask.Width+x)*3+channel] = uint8((sum + 128) >> 8)
			}
		}
	}
	return mask
}

func (a *AtlasRenderer) rasterLCDGlyph(k fontKey, g glyphItem, phase uint8, c TextAAContext) (LCDGlyphMask, error) {
	mode := SelectTextAA(c)
	if mode == TextGray {
		return LCDGlyphMask{}, fmt.Errorf("LCD composition is not eligible")
	}
	raw, e := a.rasterOutline(k, g, phase, 3, 0)
	if e != nil {
		return LCDGlyphMask{}, e
	}
	return filterLCD(raw, mode), nil
}

// BlendLCDMask writes channel-specific light coverage only onto an eligible
// final opaque buffer. Rejecting invalid destination alpha is atomic: no
// covered pixel is modified before validation completes.
func BlendLCDMask(dst *ownraster.Surface, mask LCDGlyphMask, x, y int, color uint32, clip image.Rectangle, c TextAAContext) error {
	if dst == nil || SelectTextAA(c) == TextGray || mask.Mode != SelectTextAA(c) {
		return fmt.Errorf("LCD target or mask is not eligible")
	}
	if mask.Width < 0 || mask.Width > 4096 || mask.Height < 0 || mask.Height > 4096 ||
		len(mask.RGB) != mask.Width*mask.Height*3 || dst.W <= 0 || dst.H <= 0 || dst.W > math.MaxInt/dst.H || len(dst.Pixels) != dst.W*dst.H ||
		x > math.MaxInt-mask.Width || y > math.MaxInt-mask.Height {
		return fmt.Errorf("invalid LCD mask or target")
	}
	bounds := image.Rect(x, y, x+mask.Width, y+mask.Height).Intersect(clip).Intersect(image.Rect(0, 0, dst.W, dst.H))
	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		for px := bounds.Min.X; px < bounds.Max.X; px++ {
			if dst.Pixels[py*dst.W+px]>>24 != 255 {
				return fmt.Errorf("LCD destination is not opaque")
			}
		}
	}
	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		for px := bounds.Min.X; px < bounds.Max.X; px++ {
			i := ((py-y)*mask.Width + px - x) * 3
			if mask.RGB[i]|mask.RGB[i+1]|mask.RGB[i+2] == 0 {
				continue
			}
			d := py*dst.W + px
			dst.Pixels[d] = ownraster.BlendGlyphRGB(dst.Pixels[d], color, mask.RGB[i], mask.RGB[i+1], mask.RGB[i+2])
		}
	}
	return nil
}

type adaptiveMaskKey struct {
	glyph    atlasKey
	mode     TextAA
	strength int
}
type adaptiveMask struct {
	lcd   LCDGlyphMask
	gray  ownGlyph
	bytes int
}

// AdaptiveTextStats describes actual glyph draws, fallback and mask reuse.
type AdaptiveTextStats struct {
	Gray, LCD, Darkened, Fallbacks, CacheHits int
	MaskBytes                                 int
}

// AdaptiveTextPainter is a render-thread-owned final CPU text pass. It shares
// shaping and existing grayscale atlas masks, but never puts per-channel LCD
// coverage into ordinary alpha textures. The distinct native profiles are
// bounded by both entry count and bytes.
type AdaptiveTextPainter struct {
	fontEpoch uint64
	p         *OwnPainter
	masks     map[adaptiveMaskKey]adaptiveMask
	bytes     int
	grayBlend ownraster.GlyphBlender
	// AdaptiveContrast opts into size/polarity edge compensation on ordinary grayscale.
	AdaptiveContrast bool
}

// NewAdaptiveTextPainter binds an existing live OwnPainter. Unknown output
// metadata uses the ordinary grayscale native glyph path by default.
func NewAdaptiveTextPainter(p *OwnPainter) *AdaptiveTextPainter {
	var epoch uint64
	if p != nil && p.a != nil {
		epoch = p.a.fontEpoch
	}
	return &AdaptiveTextPainter{p: p, fontEpoch: epoch, masks: make(map[adaptiveMaskKey]adaptiveMask)}
}

func (p *AdaptiveTextPainter) nativeMask(key adaptiveMaskKey, k fontKey, g glyphItem, c TextAAContext) (adaptiveMask, bool, error) {
	if m, ok := p.masks[key]; ok {
		return m, true, nil
	}
	var m adaptiveMask
	if key.mode == TextGray {
		raw, e := p.p.a.rasterOutline(k, g, key.glyph.phase, 1, key.strength)
		if e != nil {
			return m, false, e
		}
		if raw.w > 0 && raw.h > 0 {
			m.gray = ownGlyph{mask: ownraster.NewMask(raw.w, raw.h, raw.alpha), left: raw.left, top: raw.top}
			// Account for sparse coverage spans as well as raw pixels with a
			// conservative per-pixel upper bound.
			m.bytes = len(raw.alpha) * 32
		}
	} else {
		lcd, e := p.p.a.rasterLCDGlyph(k, g, key.glyph.phase, c)
		if e != nil {
			return m, false, e
		}
		m.lcd = lcd
		m.bytes = len(lcd.RGB)
	}
	const maxBytes = 8 << 20
	if m.bytes <= maxBytes {
		if len(p.masks) >= 2048 || p.bytes+m.bytes > maxBytes {
			clear(p.masks)
			p.bytes = 0
		}
		p.masks[key] = m
		p.bytes += m.bytes
	}
	return m, false, nil
}

func (p *AdaptiveTextPainter) syncFontEpoch() error {
	if p == nil || p.p == nil {
		return fmt.Errorf("adaptive text source unavailable")
	}
	if e := p.p.syncFontEpoch(); e != nil {
		return e
	}
	if p.fontEpoch != p.p.a.fontEpoch {
		clear(p.masks)
		p.bytes = 0
		p.fontEpoch = p.p.a.fontEpoch
	}
	return nil
}

// PaintLabel draws the same measured glyph run at the node's physical bounds.
// This API accepts only an opaque final destination; intermediate transparent
// layers must use the grayscale atlas/mask path for correct later composition.
// Invalid or unsupported LCD/outline masks fall back to the existing gray mask.
func (p *AdaptiveTextPainter) PaintLabel(dst *ownraster.Surface, n *Node, c TextAAContext, requestedDarkening float64) (st AdaptiveTextStats, err error) {
	if p == nil || p.p == nil || dst == nil || dst.W <= 0 || dst.H <= 0 || dst.W > math.MaxInt/dst.H || len(dst.Pixels) != dst.W*dst.H || n == nil {
		return st, fmt.Errorf("invalid adaptive text target")
	}
	if e := p.syncFontEpoch(); e != nil {
		return st, e
	}
	if n.Label == "" || n.Kind == "box" || n.Kind == "icon" {
		return st, nil
	}
	s, b := n.Style, n.Bounds
	clip := textPixelClip(b).Intersect(image.Rect(0, 0, dst.W, dst.H))
	if clip.Empty() {
		return st, nil
	}
	// Check the whole label target before drawing. The CPU Surface contract is
	// opaque; do not convert translucent storage into falsely opaque colors.
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		for x := clip.Min.X; x < clip.Max.X; x++ {
			if dst.Pixels[y*dst.W+x]>>24 != 255 {
				return st, fmt.Errorf("adaptive final surface must be opaque")
			}
		}
	}
	opacity := uint8(255)
	if c.OpacityKnown {
		if math.IsNaN(c.Opacity) || c.Opacity < 0 || c.Opacity > 1 {
			return st, fmt.Errorf("invalid text opacity")
		}
		opacity = uint8(math.Round(c.Opacity * 255))
		if opacity == 0 {
			return st, nil
		}
	}
	k := fontKeyFor(s)
	run, e := p.p.shape(k, n.Label)
	if e != nil {
		return st, e
	}
	x := b.X + s.PX
	if n.IsButton() {
		x = b.X + (b.W-run.width)/2
	}
	baseline := b.Y + b.H/2 + run.baselineOffset
	mode := SelectTextAA(c)
	strength := StemDarkeningStrength(k.size, requestedDarkening)
	if mode != TextGray {
		strength = 0
	} // LCD and optional outline profiles are independent.
	for _, g := range run.glyphs {
		key, gx, gy := glyphPosition(k, g, x, baseline)
		if mode != TextGray || strength != 0 {
			m, hit, e := p.nativeMask(adaptiveMaskKey{glyph: key, mode: mode, strength: strength}, k, g, c)
			if e == nil {
				if hit {
					st.CacheHits++
				}
				if mode != TextGray {
					if e = BlendLCDMask(dst, m.lcd, gx+m.lcd.Left, gy+m.lcd.Top, uint32(s.FG), clip, c); e != nil {
						return st, e
					}
					st.LCD++
				} else {
					p.paintGray(dst, gx+m.gray.left, gy+m.gray.top, m.gray.mask, uint32(s.FG), clip, opacity, k.size, false)
					st.Darkened++
				}
				continue
			}
			st.Fallbacks++
		}
		m, e := p.p.glyph(key)
		if e != nil {
			return st, e
		}
		p.paintGray(dst, gx+m.left, gy+m.top, m.mask, uint32(s.FG), clip, opacity, k.size, p.AdaptiveContrast)
		st.Gray++
	}
	st.MaskBytes = p.bytes
	return st, nil
}

func (p *AdaptiveTextPainter) paintGray(dst *ownraster.Surface, x, y int, m *ownraster.Mask, color uint32, clip image.Rectangle, opacity uint8, ppem float64, adaptive bool) {
	if m == nil {
		return
	}
	p.grayBlend.Adaptive = adaptive
	if opacity == 255 {
		dst.PaintGlyphMaskAtSize(x, y, m, color, clip, &p.grayBlend, ppem)
		return
	}
	bounds := image.Rect(x, y, x+m.W, y+m.H).Intersect(clip)
	if bounds.Empty() {
		return
	}
	contrast := ownraster.GlyphContrast(0)
	if adaptive {
		contrast = ownraster.AdaptiveGlyphContrast(color, dst.Pixels[bounds.Min.Y*dst.W+bounds.Min.X], ppem)
	}
	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		for px := bounds.Min.X; px < bounds.Max.X; px++ {
			cov := ownraster.GlyphAdjustedCoverage(m.Alpha[(py-y)*m.W+px-x], contrast)
			a := uint8((uint32(cov)*uint32(opacity) + 127) / 255)
			i := py*dst.W + px
			dst.Pixels[i] = ownraster.BlendGlyphRGB(dst.Pixels[i], color, a, a, a)
		}
	}
}
