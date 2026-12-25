uint64_t SDL_GetPerformanceCounter(void);
uint64_t SDL_GetPerformanceFrequency(void);
typedef struct SDL_Window SDL_Window;
typedef struct SDL_Renderer SDL_Renderer;
typedef struct SDL_Texture SDL_Texture;
typedef union { uint32_t type; unsigned char padding[56]; uint64_t align; } SDL_Event;
typedef struct { uint32_t type,timestamp,windowID,which; uint8_t button,state,clicks,padding1; int32_t x,y; } MouseButton;
int SDL_Init(uint32_t);
int SDL_SetHint(const char*,const char*);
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
uint32_t SDL_RegisterEvents(int);
int SDL_WaitEventTimeout(SDL_Event*,int);
uint32_t SDL_GetWindowID(SDL_Window*);
typedef struct { uint8_t major,minor,patch; } NativeSDLVersion;
void SDL_GetVersion(NativeSDLVersion*);
uint32_t SDL_GetMouseState(int*,int*);
void SDL_WarpMouseInWindow(SDL_Window*,int,int);
static int sdl2_version_at_least(int minor,int patch){
 NativeSDLVersion v;SDL_GetVersion(&v);
 return v.major>2 || (v.major==2 && (v.minor>minor || (v.minor==minor && v.patch>=patch)));
}
typedef struct { uint32_t format; int w,h,refresh_rate; void*driverdata; } SDL_DisplayMode;
int SDL_GetWindowDisplayIndex(SDL_Window*);
int SDL_GetCurrentDisplayMode(int,SDL_DisplayMode*);
static int window_refresh(SDL_Window*w){
 int index=SDL_GetWindowDisplayIndex(w);
 SDL_DisplayMode mode;
 return index>=0 && SDL_GetCurrentDisplayMode(index,&mode)==0 ? mode.refresh_rate : 0;
}
static int wait_event(int *x,int*y,int timeout){
 SDL_Event e;
 if(!SDL_WaitEventTimeout(&e,timeout))return 0;
 if(e.type==0x100 || (e.type==0x200 && e.padding[12]==14))return 1;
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
#include "control_motion.h"
static int wait_control_wake(double*x,double*y,double*wheel,int*key,int*mod,int*repeat,char*text,int timeout,uint32_t wake, int latest){
 SDL_Event e;if(!SDL_WaitEventTimeout(&e,timeout))return 0;
 if(wake && e.type==wake)return 9;
 if(e.type==0x100 || (e.type==0x200 && e.padding[12]==14))return 1;
 if(e.type==0x400){if(latest)latest_control_motion(&e);int a,b;memcpy(&a,e.padding+20,4);memcpy(&b,e.padding+24,4);*x=a;*y=b;return 6;}
 if(e.type==0x401||e.type==0x402){MouseButton b;memcpy(&b,&e,sizeof(b));if(b.button==1){*x=b.x;*y=b.y;return e.type==0x401?7:2;}}
 if(e.type==0x403){
  int32_t steps; uint32_t direction; float precise=0;
  memcpy(&steps,e.padding+20,4); memcpy(&direction,e.padding+24,4);
  // These fields were appended to SDL_MouseWheelEvent in different
  // runtime releases. Older libraries leave the tail unspecified.
  if(sdl2_version_at_least(0,18))memcpy(&precise,e.padding+32,4);
  if(sdl2_version_at_least(26,0)){
   int32_t mx,my;memcpy(&mx,e.padding+36,4);memcpy(&my,e.padding+40,4);*x=mx;*y=my;
  }else{
   int mx=0,my=0;SDL_GetMouseState(&mx,&my);*x=mx;*y=my;
  }
  *wheel=-64.0*(precise!=0?precise:steps)*(direction==1?-1:1);return 10;
 }
 if(e.type==0x200 && e.padding[12]==13)return 8;
 if(e.type==0x303){TextEvent b;memcpy(&b,&e,sizeof(b));memcpy(text,b.text,32);text[31]=0;return 4;}
 if(e.type==0x300){KeyEvent b;memcpy(&b,&e,sizeof(b));*key=b.keycode;*mod=b.mod;*repeat=b.repeat;return 5;}
 return 3;
}
static int wait_control(int*x,int*y,int*key,int*mod,int*repeat,char*text,int timeout){
 double px=0,py=0,wheel=0;int kind=wait_control_wake(&px,&py,&wheel,key,mod,repeat,text,timeout,0,0); *x=(int)px;*y=(int)py;return kind;
}
static int push_control_wheel(SDL_Window*w,double x,double y,double delta){
 SDL_Event e;memset(&e,0,sizeof(e));e.type=0x403;uint32_t id=SDL_GetWindowID(w);
 int32_t mx=(int32_t)x,my=(int32_t)y,steps=(int32_t)(-delta/64);float precise=(float)(-delta/64);
 memcpy(e.padding+8,&id,4);memcpy(e.padding+20,&steps,4);
 if(sdl2_version_at_least(0,18))memcpy(e.padding+32,&precise,4);
 if(sdl2_version_at_least(26,0)){
  memcpy(e.padding+36,&mx,4);memcpy(e.padding+40,&my,4);
 }else{
  // Legacy wheel events have no event-local pointer position. Move the
  // actual pointer in the fixture before injecting the wheel event.
  SDL_WarpMouseInWindow(w,mx,my);
 }
 return SDL_PushEvent(&e);
}
static int push_control_key(SDL_Window*w,int key,int mod,int repeat){
 SDL_Event e;memset(&e,0,sizeof(e));KeyEvent b;memset(&b,0,sizeof(b));b.type=0x300;b.windowID=SDL_GetWindowID(w);b.state=1;b.keycode=key;b.mod=mod;b.repeat=repeat;memcpy(&e,&b,sizeof(b));return SDL_PushEvent(&e);
}
static int wait_board_wake(double*x,double*y,int*key,char*text,int timeout,uint32_t wake){
 SDL_Event e;if(!SDL_WaitEventTimeout(&e,timeout))return 0;
 if(wake && e.type==wake)return 9;
 if(e.type==0x100 || (e.type==0x200 && e.padding[12]==14))return 1;
 if(e.type==0x402){MouseButton b;memcpy(&b,&e,sizeof(b));if(b.button==1){*x=b.x;*y=b.y;return 2;}}
 if(e.type==0x303){TextEvent b;memcpy(&b,&e,sizeof(b));memcpy(text,b.text,32);text[31]=0;return 4;}
 if(e.type==0x300){KeyEvent b;memcpy(&b,&e,sizeof(b));*key=b.keycode;return 5;}
 return 3;
}

static int wait_board(int*x,int*y,int*key,char*text,int timeout){
 double px=0,py=0;int kind=wait_board_wake(&px,&py,key,text,timeout,0); *x=(int)px;*y=(int)py;return kind;
}

typedef struct {float x,y;} FPoint;
typedef struct {uint8_t r,g,b,a;} VertexColor;
typedef struct {FPoint position;VertexColor color;FPoint tex_coord;} GPUVertex;
int SDL_SetTextureBlendMode(SDL_Texture*,int);
int SDL_SetRenderDrawBlendMode(SDL_Renderer*,int);
int SDL_RenderGeometry(SDL_Renderer*,SDL_Texture*,const GPUVertex*,int,const int*,int);
static int wait_pointer(int*x,int*y,uint32_t*ticks,int timeout){
 SDL_Event e;if(!SDL_WaitEventTimeout(&e,timeout))return 0;
 if(e.type==0x100 || (e.type==0x200 && e.padding[12]==14))return 1;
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

typedef uint8_t ColorChannel;
enum { channelMax = 255 };
static int voa_init(void){
#ifdef _WIN32
 SDL_SetHint("SDL_WINDOWS_DPI_AWARENESS","permonitorv2");
 SDL_SetHint("SDL_WINDOWS_DPI_SCALING","1");
#endif
 return SDL_Init(0x20);
}
// Legacy SDL2 derives scale from the verified output/window size ratio.
static double voa_display_scale(SDL_Window *w){(void)w;return 0;}
static SDL_Window *voa_window(const char *title,int w,int h){
 return SDL_CreateWindow(title,0x2fff0000,0x2fff0000,w,h,4|32|0x2000);
}
static SDL_Renderer *voa_renderer(SDL_Window *window,int accel){
 return SDL_CreateRenderer(window,-1,accel?2:1);
}
static void voa_start_text(SDL_Window *w){SDL_StartTextInput();}
static void voa_stop_text(SDL_Window *w){SDL_StopTextInput();}
static int voa_present(SDL_Renderer *r){SDL_RenderPresent(r);return 0;}
static const char *device_name(SDL_Renderer *r){
 const char *name=renderer_name(r);
 if(!strcmp(name,"opengl")||!strcmp(name,"opengles2"))return gl_renderer();
 return "not applicable";
}
#define voa_UpdateTexture SDL_UpdateTexture
#define voa_SetTextureBlendMode SDL_SetTextureBlendMode
#define voa_SetRenderDrawBlendMode SDL_SetRenderDrawBlendMode
#define voa_RenderGeometry SDL_RenderGeometry
#define voa_RenderClear SDL_RenderClear
static int voa_read_frame(SDL_Renderer *r, int w, int h, uint32_t format, void *dst, int pitch) {
    NativeRect rect = {0, 0, w, h};
    return SDL_RenderReadPixels(r, &rect, format, dst, pitch);
}
#define voa_RenderCopy SDL_RenderCopy
#define voa_GetRendererOutputSize SDL_GetRendererOutputSize

int SDL_SetClipboardText(const char*);
char *SDL_GetClipboardText(void);
void SDL_free(void*);
static int voa_clipboard_write(const char *s){return SDL_SetClipboardText(s)==0;}
static char *voa_clipboard_read(size_t *n){char *s=SDL_GetClipboardText();*n=s?strnlen(s,1048577):0;return s;}
