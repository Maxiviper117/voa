//go:build linux || (windows && amd64)

package ui

/*
#cgo LDFLAGS: -lSDL2 -lcairo -lharfbuzz -lrsvg-2 -lgobject-2.0 -lm
#cgo windows LDFLAGS: -lfontconfig
#include <stdlib.h>
#include <stdint.h>
#include <string.h>
typedef struct SDL_Window SDL_Window;
typedef struct SDL_Renderer SDL_Renderer;
typedef struct SDL_Texture SDL_Texture;
typedef union { uint32_t type; unsigned char padding[56]; uint64_t align; } SDL_Event;
typedef struct { uint32_t type,timestamp,windowID,which; uint8_t button,state,clicks,padding1; int32_t x,y; } MouseButton;
int SDL_Init(uint32_t);
void SDL_Quit(void);
const char* SDL_GetError(void);
SDL_Window* SDL_CreateWindow(const char*,int,int,int,int,uint32_t);
void SDL_DestroyWindow(SDL_Window*);
SDL_Renderer* SDL_CreateRenderer(SDL_Window*,int,uint32_t);
void SDL_DestroyRenderer(SDL_Renderer*);
SDL_Texture* SDL_CreateTexture(SDL_Renderer*,uint32_t,int,int,int);
void SDL_DestroyTexture(SDL_Texture*);
int SDL_UpdateTexture(SDL_Texture*,const void*,const void*,int);
int SDL_RenderClear(SDL_Renderer*);
int SDL_RenderCopy(SDL_Renderer*,SDL_Texture*,const void*,const void*);
int SDL_RenderReadPixels(SDL_Renderer*,const void*,uint32_t,void*,int);
void SDL_RenderPresent(SDL_Renderer*);
int SDL_PollEvent(SDL_Event*);
int SDL_PushEvent(SDL_Event*);
int SDL_WaitEventTimeout(SDL_Event*,int);
uint32_t SDL_GetWindowID(SDL_Window*);

typedef struct _cairo cairo_t;
typedef struct _cairo_surface cairo_surface_t;
typedef struct {double x_bearing,y_bearing,width,height,x_advance,y_advance;} text_extents;
cairo_surface_t* cairo_image_surface_create(int,int,int);
cairo_t* cairo_create(cairo_surface_t*);
void cairo_destroy(cairo_t*);
void cairo_surface_destroy(cairo_surface_t*);
void cairo_surface_flush(cairo_surface_t*);
void cairo_surface_mark_dirty(cairo_surface_t*);
unsigned char* cairo_image_surface_get_data(cairo_surface_t*);
int cairo_image_surface_get_stride(cairo_surface_t*);
int cairo_surface_write_to_png(cairo_surface_t*,const char*);
void cairo_set_source_rgb(cairo_t*,double,double,double);
void cairo_set_line_width(cairo_t*,double);
void cairo_new_path(cairo_t*);
void cairo_arc(cairo_t*,double,double,double,double,double);
void cairo_close_path(cairo_t*);
void cairo_rectangle(cairo_t*,double,double,double,double);
void cairo_fill(cairo_t*);
void cairo_stroke(cairo_t*);
void cairo_move_to(cairo_t*,double,double);
void cairo_select_font_face(cairo_t*,const char*,int,int);
void cairo_set_font_size(cairo_t*,double);
void cairo_show_text(cairo_t*,const char*);
void cairo_text_extents(cairo_t*,const char*,text_extents*);
// Cairo's Windows toy font backend uses GDI. The atlas needs an FT face
// so HarfBuzz shapes the same glyph indices that Cairo rasterizes.
#ifdef _WIN32
#include <fontconfig/fontconfig.h>
typedef struct _cairo_font_face cairo_font_face_t;
cairo_font_face_t* cairo_ft_font_face_create_for_pattern(FcPattern*);
void cairo_set_font_face(cairo_t*,cairo_font_face_t*);
void cairo_font_face_destroy(cairo_font_face_t*);
#endif
#include <stdbool.h>
static void select_font(cairo_t*c,bool mono,bool bold){
#ifdef _WIN32
 if(!FcInit())return;
 const char*name=mono?(bold?"Consolas:bold":"Consolas"):(bold?"Segoe UI:bold":"Segoe UI");
 FcPattern*p=FcNameParse((const unsigned char*)name);
 if(!p)return;
 cairo_font_face_t*face=cairo_ft_font_face_create_for_pattern(p);
 FcPatternDestroy(p);
 cairo_set_font_face(c,face);
 cairo_font_face_destroy(face);
#else
 cairo_select_font_face(c,mono?"DejaVu Sans Mono":"DejaVu Sans",0,bold);
#endif
}
static void color(cairo_t*c,uint32_t rgb){cairo_set_source_rgb(c,((rgb>>16)&255)/255.0,((rgb>>8)&255)/255.0,(rgb&255)/255.0);}
static void roundrect(cairo_t*c,double x,double y,double w,double h,double r){
 if(r<0.5){cairo_new_path(c);cairo_rectangle(c,x,y,w,h);return;}
 if(r>w/2)r=w/2;if(r>h/2)r=h/2;
 if(r<=0)return;
 cairo_new_path(c);
 cairo_arc(c,x+w-r,y+r,r,-1.57079632679,0);
 cairo_arc(c,x+w-r,y+h-r,r,0,1.57079632679);
 cairo_arc(c,x+r,y+h-r,r,1.57079632679,3.14159265359);
 cairo_arc(c,x+r,y+r,r,3.14159265359,4.71238898038);
 cairo_close_path(c);
}
static int wait_event(int *x,int*y,int timeout){
 SDL_Event e;
 if(!SDL_WaitEventTimeout(&e,timeout))return 0;
 if(e.type==0x100)return 1;
 if(e.type==0x402){MouseButton b;memcpy(&b,&e,sizeof(b));if(b.button==1){*x=b.x;*y=b.y;return 2;}}
 return 3;
}
static int push_click(SDL_Window*w,int x,int y){
 SDL_Event e;memset(&e,0,sizeof(e));MouseButton b;memset(&b,0,sizeof(b));
 b.type=0x402;b.windowID=SDL_GetWindowID(w);b.button=1;b.x=x;b.y=y;
 memcpy(&e,&b,sizeof(b));return SDL_PushEvent(&e);
}

typedef struct { int x,y,w,h; } NativeRect;
typedef struct { const char *name; uint32_t flags,num_texture_formats,texture_formats[16]; int max_texture_width,max_texture_height; } RendererInfo;
int SDL_GetRendererInfo(SDL_Renderer *,RendererInfo *);
void* SDL_GL_GetProcAddress(const char*);
void SDL_StartTextInput(void);
void SDL_StopTextInput(void);
void cairo_save(cairo_t*);
void cairo_restore(cairo_t*);
void cairo_clip(cairo_t*);
static const char* renderer_name(SDL_Renderer*r){RendererInfo i;if(SDL_GetRendererInfo(r,&i))return "unknown";return i.name;}
static const char* gl_renderer(void){
 typedef const unsigned char* (*GetString)(unsigned int);
 GetString get=(GetString)SDL_GL_GetProcAddress("glGetString");
 if(!get)return "unavailable";
 const unsigned char *v=get(0x1F01);return v?(const char*)v:"unavailable";
}
typedef struct { uint32_t type,timestamp,windowID; char text[32]; } TextEvent;
typedef struct { uint32_t type,timestamp,windowID; uint8_t state,repeat,pad2,pad3; int32_t scancode,keycode; uint16_t mod; uint32_t unused; } KeyEvent;
static int push_text(SDL_Window*w,const char*text){
 SDL_Event e;memset(&e,0,sizeof(e));TextEvent b;memset(&b,0,sizeof(b));b.type=0x303;b.windowID=SDL_GetWindowID(w);strncpy(b.text,text,31);memcpy(&e,&b,sizeof(b));return SDL_PushEvent(&e);
}
static int push_key(SDL_Window*w,int key){
 SDL_Event e;memset(&e,0,sizeof(e));KeyEvent b;memset(&b,0,sizeof(b));b.type=0x300;b.windowID=SDL_GetWindowID(w);b.state=1;b.keycode=key;memcpy(&e,&b,sizeof(b));return SDL_PushEvent(&e);
}
static int wait_control(int*x,int*y,int*key,int*mod,int*repeat,char*text,int timeout){
 SDL_Event e;if(!SDL_WaitEventTimeout(&e,timeout))return 0;
 if(e.type==0x100)return 1;
 if(e.type==0x400){memcpy(x,e.padding+20,4);memcpy(y,e.padding+24,4);return 6;}
 if(e.type==0x401||e.type==0x402){MouseButton b;memcpy(&b,&e,sizeof(b));if(b.button==1){*x=b.x;*y=b.y;return e.type==0x401?7:2;}}
 if(e.type==0x200 && e.padding[12]==13)return 8;
 if(e.type==0x303){TextEvent b;memcpy(&b,&e,sizeof(b));memcpy(text,b.text,32);text[31]=0;return 4;}
 if(e.type==0x300){KeyEvent b;memcpy(&b,&e,sizeof(b));*key=b.keycode;*mod=b.mod;*repeat=b.repeat;return 5;}
 return 3;
}
static int push_control_key(SDL_Window*w,int key,int mod,int repeat){
 SDL_Event e;memset(&e,0,sizeof(e));KeyEvent b;memset(&b,0,sizeof(b));b.type=0x300;b.windowID=SDL_GetWindowID(w);b.state=1;b.keycode=key;b.mod=mod;b.repeat=repeat;memcpy(&e,&b,sizeof(b));return SDL_PushEvent(&e);
}
static int wait_board(int*x,int*y,int*key,char*text,int timeout){
 SDL_Event e;if(!SDL_WaitEventTimeout(&e,timeout))return 0;
 if(e.type==0x100)return 1;
 if(e.type==0x402){MouseButton b;memcpy(&b,&e,sizeof(b));if(b.button==1){*x=b.x;*y=b.y;return 2;}}
 if(e.type==0x303){TextEvent b;memcpy(&b,&e,sizeof(b));memcpy(text,b.text,32);text[31]=0;return 4;}
 if(e.type==0x300){KeyEvent b;memcpy(&b,&e,sizeof(b));*key=b.keycode;return 5;}
 return 3;
}


typedef struct _cairo_scaled_font cairo_scaled_font_t;
typedef struct {unsigned long index; double x,y;} CairoGlyph;
typedef struct {double ascent,descent,height,max_x_advance,max_y_advance;} FontExtents;
cairo_scaled_font_t* cairo_get_scaled_font(cairo_t*);
cairo_scaled_font_t* cairo_scaled_font_reference(cairo_scaled_font_t*);
void cairo_scaled_font_destroy(cairo_scaled_font_t*);
void cairo_set_scaled_font(cairo_t*,cairo_scaled_font_t*);
void cairo_scaled_font_extents(cairo_scaled_font_t*,FontExtents*);
void cairo_scaled_font_glyph_extents(cairo_scaled_font_t*,const CairoGlyph*,int,text_extents*);
void cairo_show_glyphs(cairo_t*,const CairoGlyph*,int);
void* cairo_ft_scaled_font_lock_face(cairo_scaled_font_t*);
void cairo_ft_scaled_font_unlock_face(cairo_scaled_font_t*);
void cairo_line_to(cairo_t*,double,double);
void cairo_set_line_cap(cairo_t*,int);
void cairo_set_line_join(cairo_t*,int);
void cairo_translate(cairo_t*,double,double);
void cairo_scale(cairo_t*,double,double);
typedef struct hb_font_t hb_font_t;
typedef struct hb_buffer_t hb_buffer_t;
typedef struct {uint32_t codepoint,mask,cluster,var1,var2;} HBInfo;
typedef struct {int32_t x_advance,y_advance,x_offset,y_offset;uint32_t var;} HBPos;
hb_buffer_t* hb_buffer_create(void);
void hb_buffer_destroy(hb_buffer_t*);
void hb_buffer_add_utf8(hb_buffer_t*,const char*,int,unsigned int,int);
void hb_buffer_guess_segment_properties(hb_buffer_t*);
hb_font_t* hb_ft_font_create_referenced(void*);
void hb_font_destroy(hb_font_t*);
void hb_font_set_scale(hb_font_t*,int,int);
void hb_shape(hb_font_t*,hb_buffer_t*,const void*,unsigned int);
HBInfo* hb_buffer_get_glyph_infos(hb_buffer_t*,unsigned int*);
HBPos* hb_buffer_get_glyph_positions(hb_buffer_t*,unsigned int*);
typedef struct {uint32_t glyph,cluster;double x,y,advance;} ShapedGlyph;
static ShapedGlyph* shape_run(cairo_scaled_font_t*sf,const char*text,int size,int *out,double *width){
 *out=0;*width=0;
 void*face=cairo_ft_scaled_font_lock_face(sf);if(!face){*out=-1;return NULL;}
 hb_font_t*font=hb_ft_font_create_referenced(face);if(!font){cairo_ft_scaled_font_unlock_face(sf);*out=-1;return NULL;}
 hb_font_set_scale(font,size*64,size*64);
 hb_buffer_t*buf=hb_buffer_create();hb_buffer_add_utf8(buf,text,-1,0,-1);hb_buffer_guess_segment_properties(buf);hb_shape(font,buf,NULL,0);
 unsigned int n=0;HBInfo*info=hb_buffer_get_glyph_infos(buf,&n);HBPos*pos=hb_buffer_get_glyph_positions(buf,&n);
 ShapedGlyph*result=calloc(n?n:1,sizeof(ShapedGlyph));double x=0,y=0;
 if(result){for(unsigned int i=0;i<n;i++){result[i].glyph=info[i].codepoint;result[i].cluster=info[i].cluster;result[i].x=x+pos[i].x_offset/64.;result[i].y=y-pos[i].y_offset/64.;result[i].advance=pos[i].x_advance/64.;x+=result[i].advance;y-=pos[i].y_advance/64.;}*out=n;*width=x;}else{*out=-1;}
 hb_buffer_destroy(buf);hb_font_destroy(font);cairo_ft_scaled_font_unlock_face(sf);return result;
}
typedef struct {uint32_t* pixels;int w,h,left,top;} Mask;
static Mask surface_mask(cairo_surface_t *s,int w,int h,int l,int t){
 Mask m={0};m.w=w;m.h=h;m.left=l;m.top=t;
 cairo_surface_flush(s);unsigned char*data=cairo_image_surface_get_data(s);int stride=cairo_image_surface_get_stride(s);
 m.pixels=calloc((size_t)w*h,4);if(!m.pixels)return m;
 for(int y=0;y<h;y++)for(int x=0;x<w;x++){uint32_t p;memcpy(&p,data+y*stride+x*4,4);m.pixels[y*w+x]=(p&0xff000000)|0x00ffffff;}
 return m;
}
#include <math.h>
static Mask raster_glyph(cairo_scaled_font_t*sf,unsigned long id){
 CairoGlyph glyph={id,0,0};text_extents e;cairo_scaled_font_glyph_extents(sf,&glyph,1,&e);
 Mask m={0};if(e.width<=0||e.height<=0)return m;
 int l=(int)floor(e.x_bearing)-2,t=(int)floor(e.y_bearing)-2;
 int w=(int)ceil(e.x_bearing+e.width)-l+2,h=(int)ceil(e.y_bearing+e.height)-t+2;
 cairo_surface_t*s=cairo_image_surface_create(0,w,h);cairo_t*c=cairo_create(s);cairo_set_scaled_font(c,sf);cairo_set_source_rgb(c,1,1,1);
 glyph.x=-l;glyph.y=-t;cairo_show_glyphs(c,&glyph,1);m=surface_mask(s,w,h,l,t);cairo_destroy(c);cairo_surface_destroy(s);return m;
}
static void icon_path(cairo_t*c,const char*name,double x,double y,double size,uint32_t rgb){
 cairo_save(c);cairo_translate(c,x,y);cairo_scale(c,size/24.,size/24.);color(c,rgb);
 cairo_set_line_width(c,1.9);cairo_set_line_cap(c,1);cairo_set_line_join(c,1);cairo_new_path(c);
 if(!strcmp(name,"check")){cairo_move_to(c,5,12);cairo_line_to(c,10,17);cairo_line_to(c,19,7);}
 else if(!strcmp(name,"search")){cairo_arc(c,10.5,10.5,6,0,6.283185307);cairo_move_to(c,15,15);cairo_line_to(c,20,20);}
 else if(!strcmp(name,"bolt")){cairo_move_to(c,13,2);cairo_line_to(c,5,13);cairo_line_to(c,11,13);cairo_line_to(c,10,22);cairo_line_to(c,19,10);cairo_line_to(c,13,10);cairo_close_path(c);}
 else if(!strcmp(name,"grid")){cairo_rectangle(c,3,3,7,7);cairo_rectangle(c,14,3,7,7);cairo_rectangle(c,3,14,7,7);cairo_rectangle(c,14,14,7,7);}
 else if(!strcmp(name,"folder")){cairo_move_to(c,3,7);cairo_line_to(c,9,7);cairo_line_to(c,11,9);cairo_line_to(c,21,9);cairo_line_to(c,21,19);cairo_line_to(c,3,19);cairo_close_path(c);}
 else {cairo_move_to(c,12,3);cairo_line_to(c,12,21);cairo_move_to(c,3,12);cairo_line_to(c,21,12);}
 cairo_stroke(c);cairo_restore(c);
}
static Mask raster_icon(const char*name,int size){
 cairo_surface_t*s=cairo_image_surface_create(0,size,size);cairo_t*c=cairo_create(s);icon_path(c,name,0,0,size,0xffffff);Mask m=surface_mask(s,size,size,0,0);cairo_destroy(c);cairo_surface_destroy(s);return m;
}
typedef struct {float x,y;} FPoint;
typedef struct {uint8_t r,g,b,a;} VertexColor;
typedef struct {FPoint position;VertexColor color;FPoint tex_coord;} GPUVertex;
int SDL_SetTextureBlendMode(SDL_Texture*,int);
int SDL_SetRenderDrawBlendMode(SDL_Renderer*,int);
int SDL_RenderGeometry(SDL_Renderer*,SDL_Texture*,const GPUVertex*,int,const int*,int);


typedef struct _RsvgHandle RsvgHandle;
typedef struct {double x,y,width,height;} RsvgRectangle;
RsvgHandle* rsvg_handle_new_from_data(const unsigned char*,size_t,void**);
int rsvg_handle_render_document(RsvgHandle*,cairo_t*,const RsvgRectangle*,void**);
void g_object_unref(void*);
void cairo_mask_surface(cairo_t*,cairo_surface_t*,double,double);
static cairo_surface_t* svg_surface(const char*data,int size){
 RsvgHandle*h=rsvg_handle_new_from_data((const unsigned char*)data,strlen(data),NULL);if(!h)return NULL;
 cairo_surface_t*s=cairo_image_surface_create(0,size,size);cairo_t*c=cairo_create(s);
 RsvgRectangle viewport={0,0,size,size};int ok=rsvg_handle_render_document(h,c,&viewport,NULL);
 g_object_unref(h);cairo_destroy(c);if(!ok){cairo_surface_destroy(s);return NULL;}return s;
}
static Mask svg_mask(const char*data,int size){
 Mask m={0};cairo_surface_t*s=svg_surface(data,size);if(!s)return m;
 m=surface_mask(s,size,size,0,0);cairo_surface_destroy(s);return m;
}
static void svg_draw(cairo_t*c,const char*data,int size,double x,double y,uint32_t rgb){
 cairo_surface_t*s=svg_surface(data,size);if(!s)return;color(c,rgb);cairo_mask_surface(c,s,x,y);cairo_surface_destroy(s);
}


typedef struct {uint32_t type,timestamp,windowID,which,state;int32_t x,y,xrel,yrel;} MotionMouse;
static int wait_pointer(int*x,int*y,int timeout){
 SDL_Event e;if(!SDL_WaitEventTimeout(&e,timeout))return 0;
 if(e.type==0x100)return 1;
 if(e.type==0x401||e.type==0x402){MouseButton b;memcpy(&b,&e,sizeof(b));if(b.button==1){*x=b.x;*y=b.y;return e.type==0x401?2:4;}}
 if(e.type==0x400){MotionMouse b;memcpy(&b,&e,sizeof(b));*x=b.x;*y=b.y;return 3;}
 return 5;
}
static int push_pointer(SDL_Window*w,int kind,int x,int y){
 SDL_Event e;memset(&e,0,sizeof(e));
 if(kind==3){MotionMouse b;memset(&b,0,sizeof(b));b.type=0x400;b.windowID=SDL_GetWindowID(w);b.state=1;b.x=x;b.y=y;memcpy(&e,&b,sizeof(b));}
 else{MouseButton b;memset(&b,0,sizeof(b));b.type=kind==2?0x401:0x402;b.windowID=SDL_GetWindowID(w);b.button=1;b.x=x;b.y=y;memcpy(&e,&b,sizeof(b));}
 return SDL_PushEvent(&e);
}


void SDL_SetWindowSize(SDL_Window*,int,int);
void SDL_GetWindowSize(SDL_Window*,int*,int*);
int SDL_GetRendererOutputSize(SDL_Renderer*,int*,int*);
void SDL_PumpEvents(void);

*/
import "C"
import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"time"
	"unsafe"
)

type Window struct {
	w             *C.SDL_Window
	r             *C.SDL_Renderer
	t             *C.SDL_Texture
	surface       *C.cairo_surface_t
	c             *C.cairo_t
	Width, Height int
}

const pixelFormat = 372645892

func Open(title string, width, height int) (*Window, error) {
	return OpenBackend(title, width, height, false)
}
func OpenBackend(title string, width, height int, accelerated bool) (*Window, error) {
	runtime.LockOSThread()
	if C.SDL_Init(0x20) != 0 {
		runtime.UnlockOSThread()
		return nil, sdlError("init")
	}
	n := &Window{Width: width, Height: height}
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	n.w = C.SDL_CreateWindow(name, 0x2fff0000, 0x2fff0000, C.int(width), C.int(height), 4|32)
	if n.w == nil {
		err := sdlError("window")
		n.Close()
		return nil, err
	}
	flags := C.uint32_t(1)
	if accelerated {
		flags = 2
	}
	n.r = C.SDL_CreateRenderer(n.w, -1, flags)
	if n.r == nil {
		err := sdlError("renderer")
		n.Close()
		return nil, err
	}
	n.t = C.SDL_CreateTexture(n.r, pixelFormat, 1, C.int(width), C.int(height))
	if n.t == nil {
		err := sdlError("texture")
		n.Close()
		return nil, err
	}
	n.surface = C.cairo_image_surface_create(0, C.int(width), C.int(height))
	n.c = C.cairo_create(n.surface)
	C.SDL_StartTextInput()
	return n, nil
}
func sdlError(s string) error { return fmt.Errorf("SDL %s: %s", s, C.GoString(C.SDL_GetError())) }
func (n *Window) Close() {
	C.SDL_StopTextInput()
	if n.c != nil {
		C.cairo_destroy(n.c)
	}
	if n.surface != nil {
		C.cairo_surface_destroy(n.surface)
	}
	if n.t != nil {
		C.SDL_DestroyTexture(n.t)
	}
	if n.r != nil {
		C.SDL_DestroyRenderer(n.r)
	}
	if n.w != nil {
		C.SDL_DestroyWindow(n.w)
	}
	C.SDL_Quit()
	runtime.UnlockOSThread()
}
func draw(c *C.cairo_t, node *Node) {
	s, b := node.Style, node.Bounds
	if b.W <= 0 || b.H <= 0 {
		return
	}
	if s.RingWidth > 0 {
		rw := s.RingWidth
		C.color(c, C.uint32_t(s.RingColor))
		C.cairo_set_line_width(c, C.double(rw))
		C.roundrect(c, C.double(b.X-rw/2), C.double(b.Y-rw/2), C.double(b.W+rw), C.double(b.H+rw), C.double(s.Radius+rw/2))
		C.cairo_stroke(c)
	}
	if s.BG != 0 {
		C.color(c, C.uint32_t(s.BG))
		C.roundrect(c, C.double(b.X), C.double(b.Y), C.double(b.W), C.double(b.H), C.double(s.Radius))
		C.cairo_fill(c)
	}
	if s.Border {
		C.color(c, C.uint32_t(s.Stroke))
		bw := s.BorderWidth
		if bw <= 0 {
			bw = 1
		}
		C.cairo_set_line_width(c, C.double(bw))
		C.roundrect(c, C.double(b.X+bw/2), C.double(b.Y+bw/2), C.double(b.W-bw), C.double(b.H-bw), C.double(max(0, s.Radius-bw/2)))
		C.cairo_stroke(c)
	}
	if node.kind == "icon" {
		name := C.CString(node.Label)
		defer C.free(unsafe.Pointer(name))
		size := min(b.W, b.H)
		if svg := iconSVG(node.Label); svg != "" {
			data := C.CString(svg)
			defer C.free(unsafe.Pointer(data))
			C.svg_draw(c, data, C.int(size), C.double(b.X+(b.W-size)/2), C.double(b.Y+(b.H-size)/2), C.uint32_t(s.FG))
		} else {
			C.icon_path(c, name, C.double(b.X+(b.W-size)/2), C.double(b.Y+(b.H-size)/2), C.double(size), C.uint32_t(s.FG))
		}
		return
	}
	if node.kind != "box" {
		C.select_font(c, C.bool(s.Mono), C.bool(s.Bold))
		C.cairo_set_font_size(c, C.double(s.Size))
		label := C.CString(node.Label)
		defer C.free(unsafe.Pointer(label))
		var ex C.text_extents
		C.cairo_text_extents(c, label, &ex)
		x := b.X + s.PX
		if node.IsButton() {
			x = b.X + (b.W-float64(ex.width))/2 - float64(ex.x_bearing)
		}
		y := b.Y + (b.H-float64(ex.height))/2 - float64(ex.y_bearing)
		C.color(c, C.uint32_t(s.FG))
		C.cairo_move_to(c, C.double(x), C.double(y))

		if node.kind == "input" {
			C.cairo_save(c)
			C.cairo_rectangle(c, C.double(b.X+2), C.double(b.Y+2), C.double(b.W-4), C.double(b.H-4))
			C.cairo_clip(c)
		}
		C.cairo_move_to(c, C.double(x), C.double(y))
		C.cairo_show_text(c, label)
		if node.kind == "input" {
			if node.Caret >= 0 {
				letters := []rune(node.Label)
				i := min(node.Caret, len(letters))
				prefix := C.CString(string(letters[:i]))
				var px C.text_extents
				C.cairo_text_extents(c, prefix, &px)
				C.free(unsafe.Pointer(prefix))
				C.color(c, C.uint32_t(colors["indigo-300"]))
				C.cairo_rectangle(c, C.double(x+float64(px.x_advance)+1), C.double(b.Y+9), 1.5, C.double(b.H-18))
				C.cairo_fill(c)
			}
			C.cairo_restore(c)
		}

	}
	for _, child := range node.Children {
		draw(c, child)
	}
}
func (n *Window) Present(root *Node, screenshot string) error {
	root.Layout(Rect{0, 0, float64(n.Width), float64(n.Height)})
	C.color(n.c, 0x020617)
	C.cairo_rectangle(n.c, 0, 0, C.double(n.Width), C.double(n.Height))
	C.cairo_fill(n.c)
	draw(n.c, root)
	C.cairo_surface_flush(n.surface)
	if C.SDL_UpdateTexture(n.t, nil, unsafe.Pointer(C.cairo_image_surface_get_data(n.surface)), C.cairo_image_surface_get_stride(n.surface)) != 0 {
		return sdlError("upload")
	}
	if C.SDL_RenderClear(n.r) != 0 || C.SDL_RenderCopy(n.r, n.t, nil, nil) != 0 {
		return sdlError("draw")
	}
	if screenshot != "" {
		shot := C.cairo_image_surface_create(0, C.int(n.Width), C.int(n.Height))
		defer C.cairo_surface_destroy(shot)
		C.cairo_surface_flush(shot)
		if C.SDL_RenderReadPixels(n.r, nil, pixelFormat, unsafe.Pointer(C.cairo_image_surface_get_data(shot)), C.cairo_image_surface_get_stride(shot)) != 0 {
			return sdlError("read rendered pixels")
		}
		C.cairo_surface_mark_dirty(shot)
		path := C.CString(screenshot)
		defer C.free(unsafe.Pointer(path))
		if C.cairo_surface_write_to_png(shot, path) != 0 {
			return fmt.Errorf("unable to save screenshot")
		}
	}
	C.SDL_RenderPresent(n.r)
	return nil
}
func (n *Window) ClickEvent(root *Node, button string) error {
	b := root.Find(button)
	if b == nil || !b.IsButton() {
		return fmt.Errorf("button not found: %s", button)
	}
	if C.push_click(n.w, C.int(b.Bounds.X+b.Bounds.W/2), C.int(b.Bounds.Y+b.Bounds.H/2)) != 1 {
		return sdlError("enqueue click")
	}
	for limit := time.Now().Add(time.Second); time.Now().Before(limit); {
		event, changed := n.Event(root, 50)
		if event == 2 {
			if !changed {
				return fmt.Errorf("click did not hit")
			}
			return nil
		}
	}
	return fmt.Errorf("click event not received")
}
func (n *Window) Event(root *Node, timeout int) (int, bool) {
	var x, y C.int
	event := int(C.wait_event(&x, &y, C.int(timeout)))
	if event == 2 {
		return event, root.Click(float64(x), float64(y))
	}
	return event, false
}

type FrameStats struct {
	Layout, Paint, Upload, Present time.Duration
	Bytes                          int
	Nodes                          int
}

func (n *Window) Backend() (string, string) {
	name := C.GoString(C.renderer_name(n.r))
	gl := "not applicable"
	if name == "opengl" || name == "opengles2" {
		gl = C.GoString(C.gl_renderer())
	}
	return name, gl
}
func countNodes(x *Node) int {
	v := 1
	for _, c := range x.Children {
		v += countNodes(c)
	}
	return v
}
func (n *Window) Frame(root *Node, full bool, dirty []*Node, shot string) (FrameStats, error) {
	var st FrameStats
	if !full && len(dirty) == 0 {
		return st, nil
	}
	if full {
		start := time.Now()
		root.Layout(Rect{0, 0, float64(n.Width), float64(n.Height)})
		st.Layout = time.Since(start)
		start = time.Now()
		C.color(n.c, 0x020617)
		C.cairo_rectangle(n.c, 0, 0, C.double(n.Width), C.double(n.Height))
		C.cairo_fill(n.c)
		draw(n.c, root)
		C.cairo_surface_flush(n.surface)
		st.Paint = time.Since(start)
		st.Nodes = countNodes(root)
		start = time.Now()
		if C.SDL_UpdateTexture(n.t, nil, unsafe.Pointer(C.cairo_image_surface_get_data(n.surface)), C.cairo_image_surface_get_stride(n.surface)) != 0 {
			return st, sdlError("upload")
		}
		st.Upload = time.Since(start)
		st.Bytes = n.Width * n.Height * 4
	} else {
		for _, d := range dirty {
			b := d.Bounds
			x, y, w, h := int(b.X), int(b.Y), int(b.W), int(b.H)
			if w <= 0 || h <= 0 || x < 0 || y < 0 || x+w > n.Width || y+h > n.Height {
				return st, fmt.Errorf("dirty rectangle outside frame: %+v", b)
			}
			start := time.Now()
			C.cairo_save(n.c)
			C.cairo_rectangle(n.c, C.double(x), C.double(y), C.double(w), C.double(h))
			C.cairo_clip(n.c)
			C.color(n.c, 0x020617)
			C.cairo_rectangle(n.c, C.double(x), C.double(y), C.double(w), C.double(h))
			C.cairo_fill(n.c)
			draw(n.c, d)
			C.cairo_restore(n.c)
			C.cairo_surface_flush(n.surface)
			st.Paint += time.Since(start)
			st.Nodes += countNodes(d)
			start = time.Now()
			stride := int(C.cairo_image_surface_get_stride(n.surface))
			buf := unsafe.Add(unsafe.Pointer(C.cairo_image_surface_get_data(n.surface)), y*stride+x*4)
			rect := C.NativeRect{x: C.int(x), y: C.int(y), w: C.int(w), h: C.int(h)}
			if C.SDL_UpdateTexture(n.t, unsafe.Pointer(&rect), buf, C.int(stride)) != 0 {
				return st, sdlError("partial upload")
			}
			st.Upload += time.Since(start)
			st.Bytes += w * h * 4
		}
	}
	start := time.Now()
	if C.SDL_RenderClear(n.r) != 0 || C.SDL_RenderCopy(n.r, n.t, nil, nil) != 0 {
		return st, sdlError("compose")
	}
	// Persistent texture is copied each frame; no reliance on the invalidated backbuffer.
	if shot != "" {
		target := C.cairo_image_surface_create(0, C.int(n.Width), C.int(n.Height))
		defer C.cairo_surface_destroy(target)
		C.cairo_surface_flush(target)
		if C.SDL_RenderReadPixels(n.r, nil, pixelFormat, unsafe.Pointer(C.cairo_image_surface_get_data(target)), C.cairo_image_surface_get_stride(target)) != 0 {
			return st, sdlError("read frame")
		}
		C.cairo_surface_mark_dirty(target)
		path := C.CString(shot)
		defer C.free(unsafe.Pointer(path))
		if C.cairo_surface_write_to_png(target, path) != 0 {
			return st, fmt.Errorf("write PNG")
		}
	}
	C.SDL_RenderPresent(n.r)
	st.Present = time.Since(start)
	return st, nil
}
func (n *Window) BoardEvent(b *Board, timeout int) (int, bool) {
	var x, y, key C.int
	var text [32]C.char
	event := int(C.wait_board(&x, &y, &key, &text[0], C.int(timeout)))
	switch event {
	case 2:
		return event, b.Root.Click(float64(x), float64(y))
	case 4:
		b.Input(C.GoString(&text[0]))
		return event, true
	case 5:
		switch key {
		case 8:
			b.Backspace()
		case 9:
			b.Tab()
		case 1073741904:
			b.MoveCaret(-1)
		case 1073741903:
			b.MoveCaret(1)
		default:
			return event, false
		}
		return event, true
	}
	return event, false
}
func (n *Window) InjectBoard(b *Board, node *Node, txt string, key int) error {
	status := C.int(0)
	want := 0
	if node != nil {
		status = C.push_click(n.w, C.int(node.Bounds.X+node.Bounds.W/2), C.int(node.Bounds.Y+node.Bounds.H/2))
		want = 2
	} else if txt != "" {
		t := C.CString(txt)
		defer C.free(unsafe.Pointer(t))
		status = C.push_text(n.w, t)
		want = 4
	} else {
		status = C.push_key(n.w, C.int(key))
		want = 5
	}
	if status != 1 {
		return sdlError("queue input")
	}
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		event, changed := n.BoardEvent(b, 50)
		if event == want {
			if !changed {
				return fmt.Errorf("event not handled")
			}
			return nil
		}
	}
	return fmt.Errorf("event timed out")
}

const atlasSize = 1024

type atlasKey struct {
	kind, name string
	size       int
	bold, mono bool
	glyph      uint32
}
type atlasEntry struct{ x, y, w, h, left, top int }
type fontKey struct {
	size       int
	bold, mono bool
}
type fontRunKey struct {
	font fontKey
	text string
}
type glyphItem struct {
	id   uint32
	x, y float64
}
type glyphRun struct {
	glyphs                []glyphItem
	width, baselineOffset float64
}
type AtlasStats struct {
	NewGlyphs, NewIcons, CacheHits, ShapeMisses, UploadBytes, Quads, GeometryCalls int
	Layout, Prepare, Submit                                                        time.Duration
}
type AtlasRenderer struct {
	solidRanges, texturedRanges   map[*Node]vertexSpan
	motionSolid, motionText       []C.GPUVertex
	w                             *Window
	tex                           *C.SDL_Texture
	entries                       map[atlasKey]atlasEntry
	fonts                         map[fontKey]*C.cairo_scaled_font_t
	runs                          map[fontRunKey]glyphRun
	x, y, row                     int
	ready                         bool
	solid, textured               []C.GPUVertex
	solidIndices, texturedIndices []C.int
	stats                         AtlasStats
}

func NewAtlasRenderer(w *Window) (*AtlasRenderer, error) {
	a := &AtlasRenderer{w: w, entries: map[atlasKey]atlasEntry{}, fonts: map[fontKey]*C.cairo_scaled_font_t{}, runs: map[fontRunKey]glyphRun{}, x: 1, y: 1}
	a.tex = C.SDL_CreateTexture(w.r, pixelFormat, 1, atlasSize, atlasSize)
	if a.tex == nil {
		return nil, sdlError("create atlas")
	}
	if C.SDL_SetTextureBlendMode(a.tex, 1) != 0 {
		C.SDL_DestroyTexture(a.tex)
		return nil, sdlError("atlas blending")
	}
	return a, nil
}
func (a *AtlasRenderer) Close() {
	for _, f := range a.fonts {
		C.cairo_scaled_font_destroy(f)
	}
	if a.tex != nil {
		C.SDL_DestroyTexture(a.tex)
	}
}
func (a *AtlasRenderer) Counts() (int, int) { return len(a.entries), len(a.runs) }
func (a *AtlasRenderer) font(k fontKey) *C.cairo_scaled_font_t {
	if f := a.fonts[k]; f != nil {
		return f
	}
	C.select_font(a.w.c, C.bool(k.mono), C.bool(k.bold))
	C.cairo_set_font_size(a.w.c, C.double(k.size))
	f := C.cairo_scaled_font_reference(C.cairo_get_scaled_font(a.w.c))
	a.fonts[k] = f
	return f
}
func (a *AtlasRenderer) shape(k fontKey, text string) (glyphRun, error) {
	key := fontRunKey{k, text}
	if run, ok := a.runs[key]; ok {
		return run, nil
	}
	a.stats.ShapeMisses++
	f := a.font(k)
	str := C.CString(text)
	defer C.free(unsafe.Pointer(str))
	var n C.int
	var width C.double
	result := C.shape_run(f, str, C.int(k.size), &n, &width)
	if n < 0 || result == nil {
		return glyphRun{}, fmt.Errorf("font shaping failed")
	}
	defer C.free(unsafe.Pointer(result))
	var ext C.FontExtents
	C.cairo_scaled_font_extents(f, &ext)
	out := glyphRun{width: float64(width), baselineOffset: float64(ext.ascent-ext.descent) / 2}
	for _, g := range unsafe.Slice(result, int(n)) {
		out.glyphs = append(out.glyphs, glyphItem{uint32(g.glyph), float64(g.x), float64(g.y)})
	}
	if len(a.runs) >= 512 {
		a.runs = map[fontRunKey]glyphRun{}
	}
	a.runs[key] = out
	return out, nil
}
func (a *AtlasRenderer) GlyphCount(text string, size int) (int, error) {
	r, e := a.shape(fontKey{size, false, false}, text)
	return len(r.glyphs), e
}
func (a *AtlasRenderer) get(k atlasKey) (atlasEntry, error) {
	if e, ok := a.entries[k]; ok {
		a.stats.CacheHits++
		return e, nil
	}
	var m C.Mask
	if k.kind == "icon" {
		if data := iconSVG(k.name); data != "" {
			s := C.CString(data)
			m = C.svg_mask(s, C.int(k.size))
			C.free(unsafe.Pointer(s))
		} else {
			s := C.CString(k.name)
			m = C.raster_icon(s, C.int(k.size))
			C.free(unsafe.Pointer(s))
		}
		if m.pixels == nil {
			return atlasEntry{}, fmt.Errorf("icon rasterization failed: %s", k.name)
		}
	} else {
		m = C.raster_glyph(a.font(fontKey{k.size, k.bold, k.mono}), C.ulong(k.glyph))
	}
	if m.pixels != nil {
		defer C.free(unsafe.Pointer(m.pixels))
	}
	e := atlasEntry{w: int(m.w), h: int(m.h), left: int(m.left), top: int(m.top)}
	if e.w == 0 || e.h == 0 {
		a.entries[k] = e
		return e, nil
	}
	if m.pixels == nil {
		return e, fmt.Errorf("mask allocation failed")
	}
	if a.x+e.w+1 >= atlasSize {
		a.x = 1
		a.y += a.row + 2
		a.row = 0
	}
	if a.y+e.h+1 >= atlasSize || a.x+e.w+1 >= atlasSize {
		return atlasEntry{}, fmt.Errorf("atlas full; no unsafe eviction")
	}
	e.x, e.y = a.x, a.y
	rect := C.NativeRect{x: C.int(e.x), y: C.int(e.y), w: C.int(e.w), h: C.int(e.h)}
	if C.SDL_UpdateTexture(a.tex, unsafe.Pointer(&rect), unsafe.Pointer(m.pixels), C.int(e.w*4)) != 0 {
		return e, sdlError("atlas upload")
	}
	a.x += e.w + 2
	a.row = max(a.row, e.h)
	a.entries[k] = e
	if k.kind == "icon" {
		a.stats.NewIcons++
	} else {
		a.stats.NewGlyphs++
	}
	a.stats.UploadBytes += e.w * e.h * 4
	return e, nil
}
func vertex(x, y, u, v float64, col Color) C.GPUVertex {
	return C.GPUVertex{position: C.FPoint{x: C.float(x), y: C.float(y)}, color: C.VertexColor{r: C.uint8_t(col >> 16), g: C.uint8_t(col >> 8), b: C.uint8_t(col), a: 255}, tex_coord: C.FPoint{x: C.float(u), y: C.float(v)}}
}
func (a *AtlasRenderer) fill(b Rect, r float64, col Color) {
	if b.W <= 0 || b.H <= 0 {
		return
	}
	r = min(r, b.W/2, b.H/2)
	offset := len(a.solid)
	if r < 0.5 {
		a.solid = append(a.solid, vertex(b.X, b.Y, 0, 0, col), vertex(b.X+b.W, b.Y, 0, 0, col), vertex(b.X+b.W, b.Y+b.H, 0, 0, col), vertex(b.X, b.Y+b.H, 0, 0, col))
		a.solidIndices = append(a.solidIndices, C.int(offset), C.int(offset+1), C.int(offset+2), C.int(offset), C.int(offset+2), C.int(offset+3))
		return
	}
	// Rounded rectangles have an opaque inset mesh and a half-pixel
	// coverage fringe. Straight axis-aligned rectangles remain exact quads.
	a.solid = append(a.solid, vertex(b.X+b.W/2, b.Y+b.H/2, 0, 0, col))
	centers := [][2]float64{{b.X + b.W - r, b.Y + r}, {b.X + b.W - r, b.Y + b.H - r}, {b.X + r, b.Y + b.H - r}, {b.X + r, b.Y + r}}
	count := 0
	// Keep sagitta error below ~0.25px without excessive triangles on small controls.
	segments := max(2, min(16, int(math.Ceil((math.Pi/2)/(2*math.Acos(max(-1, 1-.25/r)))))))
	for k, c := range centers {
		for i := 0; i <= segments; i++ {
			ang := (-.5 + float64(k)*.5 + float64(i)/(2*float64(segments))) * math.Pi
			sn, cs := math.Sincos(ang)
			inner := max(0, r-.5)
			outer := r + .5
			edge := vertex(c[0]+cs*outer, c[1]+sn*outer, 0, 0, col)
			edge.color.a = 0
			a.solid = append(a.solid, vertex(c[0]+cs*inner, c[1]+sn*inner, 0, 0, col), edge)
			count++
		}
	}
	for i := 0; i < count; i++ {
		curr := offset + 1 + 2*i
		next := offset + 1 + 2*((i+1)%count)
		a.solidIndices = append(a.solidIndices, C.int(offset), C.int(curr), C.int(next), C.int(curr), C.int(curr+1), C.int(next), C.int(next), C.int(curr+1), C.int(next+1))
	}
}
func (a *AtlasRenderer) shapes(n *Node, parent Color) {
	start, indexStart := len(a.solid), len(a.solidIndices)
	defer func() { a.solidRanges[n] = vertexSpan{start, len(a.solid), indexStart, len(a.solidIndices)} }()
	b, s := n.Bounds, n.Style
	bg := parent
	if s.BG != 0 {
		bg = s.BG
	}
	if s.RingWidth > 0 {
		rw := s.RingWidth
		a.fill(Rect{b.X - rw, b.Y - rw, b.W + 2*rw, b.H + 2*rw}, s.Radius+rw, s.RingColor)
		if !s.Border && s.BG == 0 {
			a.fill(b, s.Radius, parent)
		}
	}
	if s.Border {
		a.fill(b, s.Radius, s.Stroke)
		bw := s.BorderWidth
		if bw <= 0 {
			bw = 1
		}
		a.fill(Rect{b.X + bw, b.Y + bw, b.W - 2*bw, b.H - 2*bw}, max(0, s.Radius-bw), bg)
	} else if s.BG != 0 {
		a.fill(b, s.Radius, bg)
	}
	if n.kind == "input" && n.Caret >= 0 {
		rr := []rune(n.Label)
		end := min(n.Caret, len(rr))
		run, err := a.shape(fontKey{int(s.Size), s.Bold, s.Mono}, string(rr[:end]))
		if err == nil {
			cx := min(b.X+b.W-3, b.X+s.PX+run.width+1)
			a.fill(Rect{cx, b.Y + 9, 1.5, max(0, b.H-18)}, 0, colors["indigo-300"])
		}
	}

	for _, c := range n.Children {
		a.shapes(c, bg)
	}
}
func (a *AtlasRenderer) quad(e atlasEntry, x, y float64, col Color, clip Rect) {
	if e.w <= 0 || e.h <= 0 {
		return
	}
	x = math.Round(x)
	y = math.Round(y)
	w, h := float64(e.w), float64(e.h)
	l, t := max(x, clip.X), max(y, clip.Y)
	r, b := min(x+w, clip.X+clip.W), min(y+h, clip.Y+clip.H)
	if r <= l || b <= t {
		return
	}
	u1, v1 := (float64(e.x)+l-x)/atlasSize, (float64(e.y)+t-y)/atlasSize
	u2, v2 := (float64(e.x)+r-x)/atlasSize, (float64(e.y)+b-y)/atlasSize
	o := len(a.textured)
	a.textured = append(a.textured, vertex(l, t, u1, v1, col), vertex(r, t, u2, v1, col), vertex(r, b, u2, v2, col), vertex(l, b, u1, v2, col))
	a.texturedIndices = append(a.texturedIndices, C.int(o), C.int(o+1), C.int(o+2), C.int(o), C.int(o+2), C.int(o+3))
	a.stats.Quads++
}
func (a *AtlasRenderer) contents(n *Node) error {
	start, indexStart := len(a.textured), len(a.texturedIndices)
	defer func() { a.texturedRanges[n] = vertexSpan{start, len(a.textured), indexStart, len(a.texturedIndices)} }()
	s, b := n.Style, n.Bounds
	if n.kind == "icon" {
		size := int(min(b.W, b.H))
		if size > 0 {
			e, err := a.get(atlasKey{kind: "icon", name: n.Label, size: size})
			if err != nil {
				return err
			}
			a.quad(e, b.X+(b.W-float64(size))/2, b.Y+(b.H-float64(size))/2, s.FG, b)
		}
	} else if n.kind != "box" && n.Label != "" {
		k := fontKey{int(s.Size), s.Bold, s.Mono}
		run, err := a.shape(k, n.Label)
		if err != nil {
			return err
		}
		x := b.X + s.PX
		if n.IsButton() {
			x = b.X + (b.W-run.width)/2
		}
		base := b.Y + b.H/2 + run.baselineOffset
		for _, g := range run.glyphs {
			e, err := a.get(atlasKey{kind: "glyph", size: k.size, bold: k.bold, mono: k.mono, glyph: g.id})
			if err != nil {
				return err
			}
			a.quad(e, x+g.x+float64(e.left), base+g.y+float64(e.top), s.FG, b)
		}
	}
	for _, c := range n.Children {
		if err := a.contents(c); err != nil {
			return err
		}
	}
	return nil
}
func (a *AtlasRenderer) measure(n *Node) error {
	if n.kind != "box" && n.kind != "icon" && n.Label != "" {
		s := n.Style
		run, err := a.shape(fontKey{int(s.Size), s.Bold, s.Mono}, n.Label)
		if err != nil {
			return err
		}
		n.measuredWidth = math.Ceil(run.width) + 3
	}
	for _, child := range n.Children {
		if err := a.measure(child); err != nil {
			return err
		}
	}
	return nil
}
func (a *AtlasRenderer) Frame(root *Node, layout bool, shot string) (AtlasStats, error) {
	a.stats = AtlasStats{}
	if layout || !a.ready {
		t := time.Now()
		if err := a.measure(root); err != nil {
			return a.stats, err
		}
		root.Layout(Rect{0, 0, float64(a.w.Width), float64(a.w.Height)})
		a.stats.Layout = time.Since(t)
		a.solidRanges = map[*Node]vertexSpan{}
		a.solid = a.solid[:0]
		a.solidIndices = a.solidIndices[:0]
		a.shapes(root, 0x020617)
		a.ready = true
	}
	t := time.Now()
	a.texturedRanges = map[*Node]vertexSpan{}
	a.textured = a.textured[:0]
	a.texturedIndices = a.texturedIndices[:0]
	if err := a.contents(root); err != nil {
		return a.stats, err
	}
	a.stats.Prepare = time.Since(t)
	t = time.Now()
	if C.SDL_SetRenderDrawBlendMode(a.w.r, 1) != 0 || C.SDL_RenderClear(a.w.r) != 0 {
		return a.stats, sdlError("clear")
	}
	draw := func(texture *C.SDL_Texture, v []C.GPUVertex, i []C.int) error {
		if len(v) == 0 {
			return nil
		}
		if C.SDL_RenderGeometry(a.w.r, texture, &v[0], C.int(len(v)), &i[0], C.int(len(i))) != 0 {
			return sdlError("geometry")
		}
		a.stats.GeometryCalls++
		return nil
	}
	if err := draw(nil, a.solid, a.solidIndices); err != nil {
		return a.stats, err
	}
	if err := draw(a.tex, a.textured, a.texturedIndices); err != nil {
		return a.stats, err
	}
	if shot != "" {
		surf := C.cairo_image_surface_create(0, C.int(a.w.Width), C.int(a.w.Height))
		defer C.cairo_surface_destroy(surf)
		C.cairo_surface_flush(surf)
		if C.SDL_RenderReadPixels(a.w.r, nil, pixelFormat, unsafe.Pointer(C.cairo_image_surface_get_data(surf)), C.cairo_image_surface_get_stride(surf)) != 0 {
			return a.stats, sdlError("read geometry")
		}
		C.cairo_surface_mark_dirty(surf)
		p := C.CString(shot)
		defer C.free(unsafe.Pointer(p))
		if C.cairo_surface_write_to_png(surf, p) != 0 {
			return a.stats, fmt.Errorf("capture failed")
		}
	}
	C.SDL_RenderPresent(a.w.r)
	a.stats.Submit = time.Since(t)
	return a.stats, nil
}

func (a *AtlasRenderer) ValidateAtlas() error {
	type pair struct {
		k atlasKey
		e atlasEntry
	}
	var slots []pair
	for k, v := range a.entries {
		if v.w <= 0 || v.h <= 0 {
			continue
		}
		if v.x < 1 || v.y < 1 || v.x+v.w >= atlasSize || v.y+v.h >= atlasSize {
			return fmt.Errorf("out-of-bounds atlas entry: %+v", k)
		}
		slots = append(slots, pair{k, v})
	}
	for i, x := range slots {
		for _, y := range slots[i+1:] {
			if x.e.x < y.e.x+y.e.w && y.e.x < x.e.x+x.e.w && x.e.y < y.e.y+y.e.h && y.e.y < x.e.y+x.e.h {
				return fmt.Errorf("atlas slot overlap: %+v and %+v", x.k, y.k)
			}
		}
	}
	return nil
}

type LayerPose struct {
	Node                        *Node
	X, Y, Scale, Angle, Opacity float64
}
type vertexSpan struct{ start, end, indexStart, indexEnd int }

func staticIndices(indices []C.int, ranges []vertexSpan) []C.int {
	ordered := append([]vertexSpan(nil), ranges...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].indexStart < ordered[j].indexStart })
	out := make([]C.int, 0, len(indices))
	at := 0
	for _, r := range ordered {
		if r.indexEnd <= r.indexStart {
			continue
		}
		out = append(out, indices[at:r.indexStart]...)
		at = r.indexEnd
	}
	return append(out, indices[at:]...)
}

func applyPose(vertices []C.GPUVertex, span vertexSpan, p LayerPose) {
	centerX := p.Node.Bounds.X + p.Node.Bounds.W/2
	centerY := p.Node.Bounds.Y + p.Node.Bounds.H/2
	sn, cs := math.Sincos(p.Angle)
	for i := span.start; i < span.end; i++ {
		v := &vertices[i]
		x, y := (float64(v.position.x)-centerX)*p.Scale, (float64(v.position.y)-centerY)*p.Scale
		v.position.x = C.float(centerX + x*cs - y*sn + p.X)
		v.position.y = C.float(centerY + x*sn + y*cs + p.Y)
		v.color.a = C.uint8_t(math.Round(float64(v.color.a) * max(0, min(1, p.Opacity))))
	}
}

// Animate independent, non-overlapping layer roots from cached base vertices.
// Frame(root,true,...) must be called when layout/style/content changes.
func (a *AtlasRenderer) MotionFrame(poses []LayerPose, shot string) (AtlasStats, error) {
	st := AtlasStats{}
	if !a.ready {
		return st, fmt.Errorf("prepare a scene first")
	}
	start := time.Now()
	a.motionSolid = append(a.motionSolid[:0], a.solid...)
	a.motionText = append(a.motionText[:0], a.textured...)
	var spans, textSpans []vertexSpan
	for _, p := range poses {
		if p.Node == nil || p.Scale < 0 {
			return st, fmt.Errorf("invalid pose")
		}
		r, ok := a.solidRanges[p.Node]
		if !ok {
			return st, fmt.Errorf("unprepared layer")
		}
		for _, other := range spans {
			if r.start < other.end && other.start < r.end {
				return st, fmt.Errorf("overlapping or nested motion layers unsupported")
			}
		}
		spans = append(spans, r)
		applyPose(a.motionSolid, r, p)
		tr := a.texturedRanges[p.Node]
		for _, other := range textSpans {
			if tr.start < other.end && other.start < tr.end {
				return st, fmt.Errorf("nested text layer unsupported")
			}
		}
		textSpans = append(textSpans, tr)
		applyPose(a.motionText, tr, p)
	}
	st.Prepare = time.Since(start)
	start = time.Now()
	if C.SDL_SetRenderDrawBlendMode(a.w.r, 1) != 0 || C.SDL_RenderClear(a.w.r) != 0 {
		return st, sdlError("motion clear")
	}
	draw := func(texture *C.SDL_Texture, v []C.GPUVertex, i []C.int) error {
		if len(v) == 0 || len(i) == 0 {
			return nil
		}
		if C.SDL_RenderGeometry(a.w.r, texture, &v[0], C.int(len(v)), &i[0], C.int(len(i))) != 0 {
			return sdlError("motion draw")
		}
		st.GeometryCalls++
		return nil
	}
	if err := draw(nil, a.motionSolid, staticIndices(a.solidIndices, spans)); err != nil {
		return st, err
	}
	if err := draw(a.tex, a.motionText, staticIndices(a.texturedIndices, textSpans)); err != nil {
		return st, err
	}
	// Draw each moving sibling layer as shape then glyphs so intersecting cards occlude correctly.
	for i, r := range spans {
		if err := draw(nil, a.motionSolid, a.solidIndices[r.indexStart:r.indexEnd]); err != nil {
			return st, err
		}
		tr := textSpans[i]
		if err := draw(a.tex, a.motionText, a.texturedIndices[tr.indexStart:tr.indexEnd]); err != nil {
			return st, err
		}
	}
	if shot != "" {
		surf := C.cairo_image_surface_create(0, C.int(a.w.Width), C.int(a.w.Height))
		defer C.cairo_surface_destroy(surf)
		C.cairo_surface_flush(surf)
		if C.SDL_RenderReadPixels(a.w.r, nil, pixelFormat, unsafe.Pointer(C.cairo_image_surface_get_data(surf)), C.cairo_image_surface_get_stride(surf)) != 0 {
			return st, sdlError("motion capture")
		}
		C.cairo_surface_mark_dirty(surf)
		p := C.CString(shot)
		defer C.free(unsafe.Pointer(p))
		if C.cairo_surface_write_to_png(surf, p) != 0 {
			return st, fmt.Errorf("motion capture failed")
		}
	}
	C.SDL_RenderPresent(a.w.r)
	st.Submit = time.Since(start)
	return st, nil
}

func (a *AtlasRenderer) PrepareMotionScene(root *Node) (AtlasStats, error) {
	a.stats = AtlasStats{}
	t := time.Now()
	if err := a.measure(root); err != nil {
		return a.stats, err
	}
	root.Layout(Rect{0, 0, float64(a.w.Width), float64(a.w.Height)})
	a.stats.Layout = time.Since(t)
	t = time.Now()
	a.solid = a.solid[:0]
	a.solidIndices = a.solidIndices[:0]
	a.solidRanges = map[*Node]vertexSpan{}
	a.shapes(root, 0x020617)
	a.textured = a.textured[:0]
	a.texturedIndices = a.texturedIndices[:0]
	a.texturedRanges = map[*Node]vertexSpan{}
	if err := a.contents(root); err != nil {
		return a.stats, err
	}
	a.stats.Prepare = time.Since(t)
	a.ready = true
	return a.stats, nil
}
func (n *Window) PointerEvent(timeout int) (kind int, x, y float64) {
	var cx, cy C.int
	kind = int(C.wait_pointer(&cx, &cy, C.int(timeout)))
	return kind, float64(cx), float64(cy)
}
func (n *Window) InjectPointer(kind int, x, y float64, handle func(int, float64, float64)) error {
	if C.push_pointer(n.w, C.int(kind), C.int(x), C.int(y)) != 1 {
		return sdlError("pointer queue")
	}
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		event, x, y := n.PointerEvent(50)
		if event == kind {
			handle(event, x, y)
			return nil
		}
	}
	return fmt.Errorf("pointer event timed out")
}

// Resize changes the actual native SDL window and verifies the drawable dimensions.
// The glyph atlas is a separate texture and remains owned by AtlasRenderer.
// RecreateDrawable fixes a headless OpenGL resize path where SDL reports the new
// size but pixel readback still contains the old EGL surface. Rebuild renderer
// and atlas together; preserve the owning Window and AtlasRenderer pointers.
func (a *AtlasRenderer) RecreateDrawable(width, height int) error {
	if width < 320 || height < 240 {
		return fmt.Errorf("invalid size")
	}
	w := a.w
	// Ask SDL for the new native size before retiring this drawable.
	C.SDL_SetWindowSize(w.w, C.int(width), C.int(height))
	C.SDL_PumpEvents()
	a.Close()
	w.Close()
	fresh, err := OpenBackend("Voa - Unified scene", width, height, true)
	if err != nil {
		return err
	}
	*w = *fresh
	var rw, rh C.int
	if C.SDL_GetRendererOutputSize(w.r, &rw, &rh) != 0 || int(rw) != width || int(rh) != height {
		return fmt.Errorf("new drawable size mismatch %dx%d", rw, rh)
	}
	next, err := NewAtlasRenderer(w)
	if err != nil {
		return err
	}
	*a = *next
	return nil
}

type NativeInput struct {
	Kind int
	X, Y float64
	Key  int
	Text string
}

func (n *Window) PollInput(timeout int) NativeInput {
	var x, y, key C.int
	var text [32]C.char
	kind := C.wait_board(&x, &y, &key, &text[0], C.int(timeout))
	return NativeInput{int(kind), float64(x), float64(y), int(key), C.GoString(&text[0])}
}
func (n *Window) InjectInput(input NativeInput) (NativeInput, error) {
	var rc C.int
	switch input.Kind {
	case 2:
		rc = C.push_click(n.w, C.int(input.X), C.int(input.Y))
	case 4:
		s := C.CString(input.Text)
		defer C.free(unsafe.Pointer(s))
		rc = C.push_text(n.w, s)
	case 5:
		rc = C.push_key(n.w, C.int(input.Key))
	default:
		return NativeInput{}, fmt.Errorf("unknown input")
	}
	if rc != 1 {
		return NativeInput{}, sdlError("inject")
	}
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		e := n.PollInput(50)
		if e.Kind == input.Kind {
			return e, nil
		}
	}
	return NativeInput{}, fmt.Errorf("input timed out")
}

func (n *Window) PollControl(timeout int) ControlInput {
	var x, y, key, mod, repeat C.int
	var txt [32]C.char
	k := int(C.wait_control(&x, &y, &key, &mod, &repeat, &txt[0], C.int(timeout)))
	return ControlInput{Kind: k, X: float64(x), Y: float64(y), Key: int(key), Shift: int(mod)&3 != 0, Repeat: repeat != 0, Text: C.GoString(&txt[0])}
}
func (n *Window) InjectControl(e ControlInput) (ControlInput, error) {
	var rc C.int
	switch e.Kind {
	case 2:
		rc = C.push_click(n.w, C.int(e.X), C.int(e.Y))
	case 4:
		t := C.CString(e.Text)
		defer C.free(unsafe.Pointer(t))
		rc = C.push_text(n.w, t)
	case 5:
		mod, rep := 0, 0
		if e.Shift {
			mod = 1
		}
		if e.Repeat {
			rep = 1
		}
		rc = C.push_control_key(n.w, C.int(e.Key), C.int(mod), C.int(rep))
	case 6:
		rc = C.push_pointer(n.w, 3, C.int(e.X), C.int(e.Y))
	case 7:
		rc = C.push_pointer(n.w, 2, C.int(e.X), C.int(e.Y))
	default:
		return ControlInput{}, fmt.Errorf("unsupported synthetic event")
	}
	if rc != 1 {
		return ControlInput{}, sdlError("inject control")
	}
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
		v := n.PollControl(50)
		if v.Kind == e.Kind {
			return v, nil
		}
	}
	return ControlInput{}, fmt.Errorf("control event timeout")
}
