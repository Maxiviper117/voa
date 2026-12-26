//go:build !android && (linux || (windows && amd64))

#include "cpu_surface.h"
#include <stdlib.h>
#include <string.h>
#ifndef VOA_NATIVE_ONLY
#ifdef VOA_SDL3_GPU
#include <SDL3/SDL.h>
#else
#include <SDL2/SDL_syswm.h>
#endif
#endif

#ifdef _WIN32
#include <windows.h>
struct VoaCPUSurface { HWND hwnd; };
#ifndef VOA_NATIVE_ONLY
VoaCPUSurface *voa_cpu_open(void *window) {
    HWND hwnd = NULL;
#ifdef VOA_SDL3_GPU
    hwnd = SDL_GetPointerProperty(SDL_GetWindowProperties(window), SDL_PROP_WINDOW_WIN32_HWND_POINTER, NULL);
#else
    SDL_SysWMinfo info; SDL_VERSION(&info.version);
    if(SDL_GetWindowWMInfo(window,&info) && info.subsystem==SDL_SYSWM_WINDOWS) hwnd=info.info.win.window;
#endif
    return voa_cpu_open_handle((uintptr_t)hwnd,NULL);
}
#endif
VoaCPUSurface *voa_cpu_open_handle(uintptr_t window,const char *display) {
    (void)display;
    if(!window) return NULL;
    VoaCPUSurface *s=calloc(1,sizeof(*s)); if(s)s->hwnd=(HWND)window; return s;
}
const char *voa_cpu_name(VoaCPUSurface *s) {(void)s;return "win32-dib";}
int voa_cpu_size(VoaCPUSurface *s,int *w,int *h) {
    RECT r; if(!GetClientRect(s->hwnd,&r))return 0;
    *w=r.right-r.left;*h=r.bottom-r.top;return *w>0 && *h>0;
}
static BITMAPINFO bitmap_info(int w,int h) {
    BITMAPINFO info={0};info.bmiHeader.biSize=sizeof(BITMAPINFOHEADER);
    info.bmiHeader.biWidth=w;info.bmiHeader.biHeight=-h;
    info.bmiHeader.biPlanes=1;info.bmiHeader.biBitCount=32;info.bmiHeader.biCompression=BI_RGB;return info;
}
int voa_cpu_submit(VoaCPUSurface *s,const uint32_t *pixels,int w,int h,const VoaDamage *rects,int count) {
    // GDI clips to the current client region if a resize races this frame.
    // The next exposure invalidates and repaints from the new drawable.
    HDC dc=GetDC(s->hwnd);if(!dc)return 0;
    BITMAPINFO info=bitmap_info(w,h);int ok=1;
    for(int i=0;i<count;i++){
        VoaDamage r=rects[i];
        int n=StretchDIBits(dc,r.x,r.y,r.w,r.h,r.x,r.y,r.w,r.h,pixels,&info,DIB_RGB_COLORS,SRCCOPY);
        if(n==0||n==(int)GDI_ERROR){ok=0;break;}
    }
    if(!GdiFlush())ok=0;
    ReleaseDC(s->hwnd,dc);return ok;
}
int voa_cpu_read(VoaCPUSurface *s,uint32_t *pixels,int w,int h) {
    HDC dc=GetDC(s->hwnd);if(!dc)return 0;
    HDC mem=CreateCompatibleDC(dc);BITMAPINFO info=bitmap_info(w,h);void *data=NULL;
    HBITMAP bm=CreateDIBSection(dc,&info,DIB_RGB_COLORS,&data,NULL,0);int ok=0;
    if(mem&&bm&&data){HGDIOBJ prev=SelectObject(mem,bm);if(prev&&prev!=HGDI_ERROR){
        if(BitBlt(mem,0,0,w,h,dc,0,0,SRCCOPY)&&GdiFlush()){
            memcpy(pixels,data,(size_t)w*h*4);ok=1;
        }
        SelectObject(mem,prev);
    }}
    if(bm)DeleteObject(bm);
    if(mem)DeleteDC(mem);
    ReleaseDC(s->hwnd,dc);
    return ok;
}
void voa_cpu_close(VoaCPUSurface *s){free(s);}
#else
#include <X11/Xlib.h>
#include <xcb/xcb.h>
#include <xcb/shm.h>
#include <sys/ipc.h>
#include <sys/shm.h>

struct VoaCPUSurface {
    xcb_connection_t *c; xcb_window_t window; xcb_gcontext_t gc;
    xcb_shm_seg_t seg; uint32_t *memory; int w,h; uint8_t depth, completion;
};
static int checked(xcb_connection_t *c,xcb_void_cookie_t cookie){
    xcb_generic_error_t *e=xcb_request_check(c,cookie);int ok=!e&&!xcb_connection_has_error(c);free(e);return ok;
}
static void release_buffer(VoaCPUSurface *s){
    if(s->memory){checked(s->c,xcb_shm_detach_checked(s->c,s->seg));shmdt(s->memory);s->memory=NULL;}
    s->w=s->h=0;
}
void voa_cpu_close(VoaCPUSurface *s){
    if(!s)return;
    release_buffer(s);
    if(s->gc)xcb_free_gc(s->c,s->gc);
    xcb_disconnect(s->c);
    free(s);
}
int voa_cpu_size(VoaCPUSurface *s,int *w,int *h){
    xcb_get_geometry_reply_t *g=xcb_get_geometry_reply(s->c,xcb_get_geometry(s->c,s->window),NULL);
    if(!g)return 0;
    *w=g->width; *h=g->height;
    free(g);
    return *w>0&&*h>0;
}
static int allocate_buffer(VoaCPUSurface *s,int w,int h){
    if(w==s->w&&h==s->h&&s->memory)return 1;
    release_buffer(s);
    int id=shmget(IPC_PRIVATE,(size_t)w*h*4,IPC_CREAT|0600);if(id<0)return 0;
    void *p=shmat(id,NULL,0);if(p==(void*)-1){shmctl(id,IPC_RMID,NULL);return 0;}
    xcb_shm_seg_t seg=xcb_generate_id(s->c);
    int ok=checked(s->c,xcb_shm_attach_checked(s->c,seg,id,1));
    // The server has attached before marking for deletion; kernel releases
    // the private segment after both process mappings are detached.
    shmctl(id,IPC_RMID,NULL);
    if(!ok){shmdt(p);return 0;}
    s->seg=seg;s->memory=p;s->w=w;s->h=h;return 1;
}
#ifndef VOA_NATIVE_ONLY
VoaCPUSurface *voa_cpu_open(void *window){
    Display *d=NULL;unsigned long xid=0;
#ifdef VOA_SDL3_GPU
    SDL_PropertiesID props=SDL_GetWindowProperties(window);
    d=SDL_GetPointerProperty(props,SDL_PROP_WINDOW_X11_DISPLAY_POINTER,NULL);
    xid=(unsigned long)SDL_GetNumberProperty(props,SDL_PROP_WINDOW_X11_WINDOW_NUMBER,0);
#else
#ifdef SDL_VIDEO_DRIVER_X11
    SDL_SysWMinfo info;SDL_VERSION(&info.version);
    if(SDL_GetWindowWMInfo(window,&info)&&info.subsystem==SDL_SYSWM_X11){d=info.info.x11.display;xid=info.info.x11.window;}
#endif
#endif
    if(!d||!xid)return NULL;
    XSync(d,False); // establish the SDL-created window on the independent connection
    return voa_cpu_open_handle((uintptr_t)xid,DisplayString(d));
}
#endif
VoaCPUSurface *voa_cpu_open_handle(uintptr_t xid,const char *display){
    if(!xid)return NULL;
    // Dedicated connection: presentation can never consume host events.
    xcb_connection_t *c=xcb_connect(display,NULL);
    if(!c||xcb_connection_has_error(c)){if(c)xcb_disconnect(c);return NULL;}
    VoaCPUSurface *s=calloc(1,sizeof(*s));if(!s){xcb_disconnect(c);return NULL;}
    s->c=c;s->window=(xcb_window_t)xid;
    xcb_get_window_attributes_reply_t *attrs=xcb_get_window_attributes_reply(c,xcb_get_window_attributes(c,s->window),NULL);
    xcb_get_geometry_reply_t *g=xcb_get_geometry_reply(c,xcb_get_geometry(c,s->window),NULL);
    if(!attrs||!g){free(attrs);free(g);voa_cpu_close(s);return NULL;}
    s->depth=g->depth;int w=g->width,h=g->height;
    const xcb_setup_t *setup=xcb_get_setup(c);int format=0,visual=0;
    for(xcb_format_iterator_t i=xcb_setup_pixmap_formats_iterator(setup);i.rem;xcb_format_next(&i))
        if(i.data->depth==g->depth&&i.data->bits_per_pixel==32&&i.data->scanline_pad==32)format=1;
    for(xcb_screen_iterator_t sc=xcb_setup_roots_iterator(setup);sc.rem;xcb_screen_next(&sc))
        for(xcb_depth_iterator_t dep=xcb_screen_allowed_depths_iterator(sc.data);dep.rem;xcb_depth_next(&dep))
            for(xcb_visualtype_iterator_t v=xcb_depth_visuals_iterator(dep.data);v.rem;xcb_visualtype_next(&v))
                if(v.data->visual_id==attrs->visual&&v.data->red_mask==0xff0000&&v.data->green_mask==0xff00&&v.data->blue_mask==0xff)visual=1;
    free(attrs);free(g);
    uint32_t endian=1;
    const xcb_query_extension_reply_t *shm=xcb_get_extension_data(c,&xcb_shm_id);
    if(!format||!visual||setup->image_byte_order!=XCB_IMAGE_ORDER_LSB_FIRST||*(uint8_t*)&endian!=1||!shm||!shm->present||w<1||h<1||w>16384||h>16384||(uint64_t)w*h>(32u<<20)){voa_cpu_close(s);return NULL;}
    xcb_gcontext_t gc=xcb_generate_id(c);
    if(!checked(c,xcb_create_gc_checked(c,gc,s->window,0,NULL))){voa_cpu_close(s);return NULL;}
    s->gc=gc;
    s->completion=shm->first_event+XCB_SHM_COMPLETION;
    if(!allocate_buffer(s,w,h)){voa_cpu_close(s);return NULL;}return s;
}
const char *voa_cpu_name(VoaCPUSurface *s){(void)s;return "x11-shm";}
int voa_cpu_submit(VoaCPUSurface *s,const uint32_t *pixels,int w,int h,const VoaDamage *rects,int count){
    if(!allocate_buffer(s,w,h))return 0;
    if(!count)return 1;
    // Copy only dirty rows into render-owned, reusable SHM. Request errors
    // are checked and completion events fence the actual shared-memory reads.
    xcb_void_cookie_t *cookies=malloc((size_t)count*sizeof(*cookies));if(!cookies)return 0;
    for(int i=0;i<count;i++){
        VoaDamage r=rects[i];
        for(int y=r.y;y<r.y+r.h;y++)memcpy(s->memory+(size_t)y*w+r.x,pixels+(size_t)y*w+r.x,(size_t)r.w*4);
        cookies[i]=xcb_shm_put_image_checked(s->c,s->window,s->gc,w,h,r.x,r.y,r.w,r.h,r.x,r.y,s->depth,XCB_IMAGE_FORMAT_Z_PIXMAP,1,s->seg,0);
    }
    // One reply fences the entire batch, then retrieve checked errors without
    // a separate synchronization round trip per dirty rectangle.
    xcb_get_input_focus_reply_t *fence=xcb_get_input_focus_reply(s->c,xcb_get_input_focus(s->c),NULL);
    int ok=fence!=NULL;free(fence);
    int pending=0;
    for(int i=0;i<count;i++){
        if(checked(s->c,cookies[i]))pending++;
        else ok=0;
    }
    free(cookies);
    // MIT-SHM's completion event, not merely a protocol reply, certifies
    // that the server finished using the source segment. This connection
    // carries only our own drawing requests and never consumes SDL events.
    while(pending>0){
        xcb_generic_event_t *event=xcb_wait_for_event(s->c);
        if(!event)return 0;
        if((event->response_type&0x7f)==s->completion){
            xcb_shm_completion_event_t *done=(xcb_shm_completion_event_t*)event;
            if(done->shmseg==s->seg&&done->drawable==s->window&&done->offset==0)pending--;
        }
        free(event);
    }
    return ok;
}
int voa_cpu_read(VoaCPUSurface *s,uint32_t *pixels,int w,int h){
    xcb_get_image_reply_t *r=xcb_get_image_reply(s->c,xcb_get_image(s->c,XCB_IMAGE_FORMAT_Z_PIXMAP,s->window,0,0,w,h,0xffffffff),NULL);
    if(!r)return 0;
    size_t bytes=(size_t)w*h*4;
    int ok=(size_t)xcb_get_image_data_length(r)==bytes;
    if(ok)memcpy(pixels,xcb_get_image_data(r),bytes);
    free(r);
    return ok;
}
#endif
