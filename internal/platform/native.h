// Native SDL, Cairo and HarfBuzz declarations shared by the transitional UI backend.
#ifndef VOA_NATIVE_H
#define VOA_NATIVE_H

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
typedef struct { uint32_t format; int w,h,refresh_rate; void*driverdata; } SDL_DisplayMode;
int SDL_GetWindowDisplayIndex(SDL_Window*);
int SDL_GetCurrentDisplayMode(int,SDL_DisplayMode*);
static int window_refresh(SDL_Window*w){
 int index=SDL_GetWindowDisplayIndex(w);
 SDL_DisplayMode mode;
 return index>=0 && SDL_GetCurrentDisplayMode(index,&mode)==0 ? mode.refresh_rate : 0;
}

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
static int wait_pointer(int*x,int*y,uint32_t*ticks,int timeout){
 SDL_Event e;if(!SDL_WaitEventTimeout(&e,timeout))return 0;
 if(e.type==0x100)return 1;
 if(e.type==0x401||e.type==0x402){MouseButton b;memcpy(&b,&e,sizeof(b));if(b.button==1){*ticks=b.timestamp;*x=b.x;*y=b.y;return e.type==0x401?2:4;}}
 if(e.type==0x400){MotionMouse b;memcpy(&b,&e,sizeof(b));*ticks=b.timestamp;*x=b.x;*y=b.y;return 3;}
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


#endif
