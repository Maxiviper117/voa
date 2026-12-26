//go:build !android && (linux || (windows && amd64))

package platform

/*
#include "native.h"
void hb_buffer_reset(hb_buffer_t*);
void hb_ft_font_changed(hb_font_t*);
typedef struct {
 void *face;
 hb_font_t *font;
 hb_buffer_t *buffer;
} OwnShapeSession;
static void own_shape_close(OwnShapeSession *s) {
 if(!s)return;
 if(s->font)hb_font_destroy(s->font);
 if(s->buffer)hb_buffer_destroy(s->buffer);
 free(s);
}
static OwnShapeSession *own_shape_new(void) {
 OwnShapeSession *s=calloc(1,sizeof(OwnShapeSession));
 if(s)s->buffer=hb_buffer_create();
 return s;
}
static int own_shape_len(OwnShapeSession *s,cairo_scaled_font_t *sf, const char *text, int length, int size, HBInfo **infos, HBPos **positions) {
 void *face=cairo_ft_scaled_font_lock_face(sf);
 if(!face)return -1;
 if(s->face!=face || !s->font) {
  if(s->font)hb_font_destroy(s->font);
  s->font=hb_ft_font_create_referenced(face);s->face=face;
 }
 if(!s->font||!s->buffer){cairo_ft_scaled_font_unlock_face(sf);return -1;}
 // Cairo can restore a different size on the shared FreeType face.
 hb_ft_font_changed(s->font);
 hb_font_set_scale(s->font,size*64,size*64);
 hb_buffer_reset(s->buffer);
 hb_buffer_add_utf8(s->buffer,text,length,0,length);
 hb_buffer_guess_segment_properties(s->buffer);
 hb_shape(s->font,s->buffer,NULL,0);
 unsigned int n=0;
 *infos=hb_buffer_get_glyph_infos(s->buffer,&n);
 *positions=hb_buffer_get_glyph_positions(s->buffer,&n);
 cairo_ft_scaled_font_unlock_face(sf);
 return n;
}
static int own_shape(OwnShapeSession *s,cairo_scaled_font_t *sf,const char *text,int size,HBInfo **infos,HBPos **positions) {
 return own_shape_len(s,sf,text,-1,size,infos,positions);
}
typedef struct { int count; HBInfo *infos; HBPos *positions; double baseline,height; } OwnShapeResult;
static OwnShapeResult own_shape_borrow(OwnShapeSession *s,cairo_scaled_font_t *sf,const char *text,int length,int size) {
 OwnShapeResult r={0};
 r.count=own_shape_len(s,sf,text,length,size,&r.infos,&r.positions);
 FontExtents ext;
 cairo_scaled_font_extents(sf,&ext);
 r.baseline=(ext.ascent-ext.descent)/2.;
 r.height=ext.ascent+ext.descent;
 return r;
}
*/
import "C"
import (
	"fmt"
	"runtime"
	"unsafe"
)

type ownShapePool struct {
	sessions map[fontKey]*C.OwnShapeSession
	runs     map[fontRunKey]glyphRun
	fifo     []fontRunKey
	head     int
}

func newOwnShapePool() *ownShapePool {
	return &ownShapePool{sessions: map[fontKey]*C.OwnShapeSession{}, runs: map[fontRunKey]glyphRun{}, fifo: make([]fontRunKey, 0, 4096)}
}
func (p *ownShapePool) close() {
	for _, s := range p.sessions {
		C.own_shape_close(s)
	}
	clear(p.sessions)
}
func (p *ownShapePool) shape(a *AtlasRenderer, k fontKey, text string) (glyphRun, error) {
	key := fontRunKey{k, text}
	if r, ok := p.runs[key]; ok {
		return r, nil
	}
	if k.complexFont() || needsComplexText(text) {
		return a.shape(k, text)
	}
	s := p.sessions[k]
	if s == nil {
		s = C.own_shape_new()
		if s == nil {
			return glyphRun{}, fmt.Errorf("shape session allocation")
		}
		p.sessions[k] = s
	}
	f := a.font(k)
	str := C.CString(text)
	defer C.free(unsafe.Pointer(str))
	var info *C.HBInfo
	var pos *C.HBPos
	n := int(C.own_shape(s, f, str, C.int(k.size), &info, &pos))
	if n < 0 {
		return glyphRun{}, fmt.Errorf("pooled shaping failed")
	}
	var ext C.FontExtents
	C.cairo_scaled_font_extents(f, &ext)
	run := glyphRun{baselineOffset: float64(ext.ascent-ext.descent) / 2, height: float64(ext.ascent + ext.descent)}
	if n > 0 {
		run.glyphs = make([]glyphItem, 0, n)
	}
	infos, poses := unsafe.Slice(info, n), unsafe.Slice(pos, n)
	var x, y float64
	for i, g := range infos {
		v := poses[i]
		if g.codepoint == 0 {
			return a.shape(k, text)
		}
		run.glyphs = append(run.glyphs, glyphItem{id: uint32(g.codepoint), x: x + float64(v.x_offset)/64, y: y - float64(v.y_offset)/64, cluster: int(g.cluster), advance: float64(v.x_advance) / 64})
		x += float64(v.x_advance) / 64
		y -= float64(v.y_advance) / 64
	}
	run.width = x
	if len(text) > maxCachedRunBytes {
		return run, nil
	}
	if len(p.fifo) == cap(p.fifo) {
		delete(p.runs, p.fifo[p.head])
		p.fifo[p.head] = key
		p.head = (p.head + 1) % cap(p.fifo)
	} else {
		p.fifo = append(p.fifo, key)
	}
	p.runs[key] = run
	return run, nil
}

// shapeBorrowed consumes caller-owned UTF-8 bytes synchronously. HarfBuzz copies
// its input into the reusable buffer; it does not retain the Go address.
// Unlike cached shape(), no cache insertion or retained Go string is required.
func (p *ownShapePool) shapeBorrowed(a *AtlasRenderer, k fontKey, text string, raw []byte, scratch []glyphItem) (glyphRun, error) {
	if k.complexFont() {
		if raw != nil {
			text = string(raw)
		}
		return borrowedComplex(a, k, text, scratch)
	}
	if raw != nil {
		// No conversion for hot ASCII rows. Complex scripts take a shared, fully
		// itemized path and copy to caller storage before returning.
		for _, b := range raw {
			if b >= 128 {
				if needsComplexText(string(raw)) {
					return borrowedComplex(a, k, string(raw), scratch)
				}
				break
			}
		}
	} else if needsComplexText(text) {
		return borrowedComplex(a, k, text, scratch)
	}
	s := p.sessions[k]
	if s == nil {
		s = C.own_shape_new()
		if s == nil {
			return glyphRun{}, fmt.Errorf("shape session allocation")
		}
		p.sessions[k] = s
	}
	var ptr *byte
	var n int
	if raw != nil {
		if len(raw) > 0 {
			ptr = &raw[0]
		}
		n = len(raw)
	} else {
		ptr = unsafe.StringData(text)
		n = len(text)
	}
	if n == 0 {
		return glyphRun{glyphs: scratch[:0]}, nil
	}
	if n > 1<<30 {
		return glyphRun{}, fmt.Errorf("text exceeds supported length")
	}
	result := C.own_shape_borrow(s, a.font(k), (*C.char)(unsafe.Pointer(ptr)), C.int(n), C.int(k.size))
	runtime.KeepAlive(text)
	runtime.KeepAlive(raw)
	if result.count < 0 {
		return glyphRun{}, fmt.Errorf("borrowed shaping failed")
	}
	count := int(result.count)
	infos, poses := unsafe.Slice(result.infos, count), unsafe.Slice(result.positions, count)
	if cap(scratch) < count {
		scratch = make([]glyphItem, 0, count)
	}
	run := glyphRun{glyphs: scratch[:0], baselineOffset: float64(result.baseline), height: float64(result.height)}
	var x, y float64
	for i, g := range infos {
		v := poses[i]
		if g.codepoint == 0 {
			if raw != nil {
				text = string(raw)
			}
			return borrowedComplex(a, k, text, scratch)
		}
		run.glyphs = append(run.glyphs, glyphItem{id: uint32(g.codepoint), x: x + float64(v.x_offset)/64, y: y - float64(v.y_offset)/64, cluster: int(g.cluster), advance: float64(v.x_advance) / 64})
		x += float64(v.x_advance) / 64
		y -= float64(v.y_advance) / 64
	}
	run.width = x
	return run, nil
}

func borrowedComplex(a *AtlasRenderer, k fontKey, text string, scratch []glyphItem) (glyphRun, error) {
	run, e := a.shape(k, text)
	if e != nil {
		return run, e
	}
	run.glyphs = append(scratch[:0], run.glyphs...)
	return run, nil
}
