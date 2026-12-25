//go:build linux && nativewayland

#define _GNU_SOURCE
#include "host.h"
#include <wayland-client.h>
#include "xdg-shell-client-protocol.h"
#include "text-input-unstable-v3-client-protocol.h"
#include "viewporter-client-protocol.h"
#include "fractional-scale-v1-client-protocol.h"
#include "xdg-decoration-unstable-v1-client-protocol.h"
#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <poll.h>
#include <pthread.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>

#define SLOT_COUNT 3
#define OUTPUT_COUNT 32
#define MAX_PIXELS (32u<<20)
typedef struct Slot Slot;
typedef struct Output Output;
struct Slot {
    struct VoaWL *host;
    struct wl_buffer *buffer;
    uint32_t *pixels;
    size_t bytes;
    int w,h,busy,valid;
    VoaWLRect pending;
};
struct Output {
    struct VoaWL *host;
    struct wl_output *proxy;
    uint32_t name;
    int scale,refresh,entered;
};
struct VoaWL {
    pthread_t owner;
    VoaWLInputState *input;
    VoaWLDecor *chrome;
    int pipefd[2],fixture,failed,closing,woken,dirty,configured,suspended;
    int sync_done,lw,lh,pendingW,pendingH,pendingSuspended;
    int clientDecor,pendingClientDecor,maximized,pendingMaximized,fullscreen,pendingFullscreen,active,pendingActive;
    int decorCaps,minW,minH;
    int scale120,preferredScale,fractionalScale,refresh;
    uint32_t acked;
    uint64_t commits,releases,copied,gpuStages;
    int gpuPrepared,gpuW,gpuH,gpuScale,gpuLW,gpuLH;
    uint32_t gpuAck;
    struct wl_display *display;
    struct wl_registry *registry;
    struct wl_compositor *compositor;
    struct wl_subcompositor *subcompositor;
    struct wl_shm *shm;
    struct wl_data_device_manager *dataManager;
    struct wl_surface *surface;
    struct xdg_wm_base *wm;
    struct xdg_surface *xdg;
    struct xdg_toplevel *top;
    struct wp_viewporter *viewporter;
    struct wp_viewport *viewport;
    struct wp_fractional_scale_manager_v1 *fractionalManager;
    struct wp_fractional_scale_v1 *fractional;
    struct zxdg_decoration_manager_v1 *decorationManager;
    struct zxdg_toplevel_decoration_v1 *decoration;
    Output outputs[OUTPUT_COUNT];
    Slot slots[SLOT_COUNT];
    int last;
};

static int owner(VoaWL *h){return h&&pthread_equal(h->owner,pthread_self());}
static int ok_size(int w,int h){return w>0&&h>0&&w<=16384&&h<=16384&&(uint64_t)w*h<=MAX_PIXELS;}
static int pixels(int n,int scale){return (int)(((int64_t)n*scale+60)/120);}
static int dimensions(VoaWL *h,int *w,int *height){
    if(!h||!h->configured||h->failed)return 0;
    *w=pixels(h->lw,h->scale120);*height=pixels(h->lh,h->scale120);
    return ok_size(*w,*height);
}
static int64_t now_ms(void){struct timespec t;clock_gettime(CLOCK_MONOTONIC,&t);return (int64_t)t.tv_sec*1000+t.tv_nsec/1000000;}
static int min_i(int a,int b){return a<b?a:b;}
static int max_i(int a,int b){return a>b?a:b;}
static VoaWLRect join(VoaWLRect a,VoaWLRect b){
    if(a.w<=0||a.h<=0)return b;
    if(b.w<=0||b.h<=0)return a;
    int x=min_i(a.x,b.x),y=min_i(a.y,b.y);
    return (VoaWLRect){x,y,max_i(a.x+a.w,b.x+b.w)-x,max_i(a.y+a.h,b.y+b.h)-y};
}
static int valid_rect(VoaWLRect r,int w,int h){return r.x>=0&&r.y>=0&&r.w>0&&r.h>0&&r.x<=w&&r.y<=h&&r.w<=w-r.x&&r.h<=h-r.y;}
static void recalc(VoaWL *h){
    int scale=120,refresh=0;
    for(int i=0;i<OUTPUT_COUNT;i++)if(h->outputs[i].entered){
        scale=max_i(scale,h->outputs[i].scale*120);
        refresh=max_i(refresh,h->outputs[i].refresh);
    }
    if(h->preferredScale>0)scale=h->preferredScale*120;
    if(h->fractionalScale>0&&h->viewport)scale=h->fractionalScale;
    if(h->fixture&&h->fractionalScale>0)scale=h->fractionalScale;
    if(scale<60||scale>960){h->failed=1;return;}
    if(h->configured&&!ok_size(pixels(h->lw,scale),pixels(h->lh,scale))){h->failed=1;return;}
    if(scale!=h->scale120){h->scale120=scale;h->dirty=1;voa_input_surface(h->input,h->surface,h->compositor,h->shm,scale);}
    h->refresh=refresh>0?(refresh+500)/1000:0;
}
static void configure(VoaWL *h,uint32_t serial,int w,int height,int suspended){
    if(w>0)h->lw=w;
    if(height>0)h->lh=height;
    if(!ok_size(h->lw,h->lh)||!ok_size(pixels(h->lw,h->scale120),pixels(h->lh,h->scale120))){h->failed=1;return;}
    h->acked=serial;h->configured=1;h->suspended=suspended;h->dirty=1;voa_input_drop_suspend(h->input,suspended);
}
static void on_ping(void *data,struct xdg_wm_base *wm,uint32_t serial){(void)data;xdg_wm_base_pong(wm,serial);}
static const struct xdg_wm_base_listener wm_listener={.ping=on_ping};
static void on_top_configure(void *data,struct xdg_toplevel *top,int32_t w,int32_t h,struct wl_array *states){
    (void)top;VoaWL *v=data;v->pendingW=w;v->pendingH=h;v->pendingSuspended=0;v->pendingMaximized=v->pendingFullscreen=v->pendingActive=0;
    uint32_t *s;wl_array_for_each(s,states){
        if(*s==XDG_TOPLEVEL_STATE_SUSPENDED)v->pendingSuspended=1;
        if(*s==XDG_TOPLEVEL_STATE_MAXIMIZED)v->pendingMaximized=1;
        if(*s==XDG_TOPLEVEL_STATE_FULLSCREEN)v->pendingFullscreen=1;
        if(*s==XDG_TOPLEVEL_STATE_ACTIVATED)v->pendingActive=1;
    }
}
static void on_top_close(void *data,struct xdg_toplevel *top){(void)top;((VoaWL*)data)->closing=1;}
static void on_top_bounds(void *data,struct xdg_toplevel *top,int32_t w,int32_t h){(void)data;(void)top;(void)w;(void)h;}
static void on_top_caps(void *data,struct xdg_toplevel *top,struct wl_array *caps){
    (void)top;VoaWL*h=data;int supported=0;uint32_t*c;
    wl_array_for_each(c,caps){
        if(*c==XDG_TOPLEVEL_WM_CAPABILITIES_WINDOW_MENU)supported|=VOA_DECOR_CAP_MENU;
        if(*c==XDG_TOPLEVEL_WM_CAPABILITIES_MAXIMIZE)supported|=VOA_DECOR_CAP_MAX;
        if(*c==XDG_TOPLEVEL_WM_CAPABILITIES_MINIMIZE)supported|=VOA_DECOR_CAP_MIN;
    }
    if(supported!=h->decorCaps){h->decorCaps=supported;h->dirty=1;h->gpuPrepared=0;}
}
static const struct xdg_toplevel_listener top_listener={.configure=on_top_configure,.close=on_top_close,.configure_bounds=on_top_bounds,.wm_capabilities=on_top_caps};
static void on_xdg_configure(void *data,struct xdg_surface *xdg,uint32_t serial){
    VoaWL *h=data;xdg_surface_ack_configure(xdg,serial);
    h->clientDecor=h->pendingClientDecor;h->maximized=h->pendingMaximized;h->fullscreen=h->pendingFullscreen;h->active=h->pendingActive;
    int w=h->pendingW,height=h->pendingH;
    voa_decor_content_size(h->clientDecor,h->maximized,h->fullscreen,&w,&height);
    VoaWLDecorGeometry g;
    if(voa_decor_geometry(h->clientDecor,h->maximized,h->fullscreen,1,1,h->scale120,h->active,h->decorCaps,&g)){
        int mw=g.title?120+2*g.border:1,mh=1+g.title+g.border;
        if(mw!=h->minW||mh!=h->minH){xdg_toplevel_set_min_size(h->top,mw,mh);h->minW=mw;h->minH=mh;}
    }
    configure(h,serial,w,height,h->pendingSuspended);
    h->pendingW=0;h->pendingH=0;
}
static const struct xdg_surface_listener xdg_listener={.configure=on_xdg_configure};
static void on_fractional(void *data,struct wp_fractional_scale_v1 *f,uint32_t scale){
    (void)f;VoaWL *h=data;if(scale<60||scale>960){h->failed=1;return;}h->fractionalScale=(int)scale;recalc(h);
}
static const struct wp_fractional_scale_v1_listener fractional_listener={.preferred_scale=on_fractional};
static void on_decor(void *data,struct zxdg_toplevel_decoration_v1 *decor,uint32_t mode){(void)decor;((VoaWL*)data)->pendingClientDecor=mode!=ZXDG_TOPLEVEL_DECORATION_V1_MODE_SERVER_SIDE;}
static const struct zxdg_toplevel_decoration_v1_listener decor_listener={.configure=on_decor};
static void output_geometry(void *d,struct wl_output *p,int32_t x,int32_t y,int32_t pw,int32_t ph,int32_t sub,const char *make,const char *model,int32_t transform){
    (void)d;(void)p;(void)x;(void)y;(void)pw;(void)ph;(void)sub;(void)make;(void)model;(void)transform;
}
static void output_mode(void *d,struct wl_output *p,uint32_t flags,int32_t w,int32_t h,int32_t refresh){
    (void)p;(void)w;(void)h;Output *o=d;if(flags&WL_OUTPUT_MODE_CURRENT)o->refresh=refresh;
}
static void output_done(void *d,struct wl_output *p){(void)p;Output *o=d;recalc(o->host);}
static void output_scale(void *d,struct wl_output *p,int32_t scale){(void)p;Output *o=d;o->scale=max_i(1,min_i(8,scale));}
static const struct wl_output_listener output_listener={.geometry=output_geometry,.mode=output_mode,.done=output_done,.scale=output_scale};
static void surface_enter(void *d,struct wl_surface *s,struct wl_output *p){
    (void)s;VoaWL *h=d;for(int i=0;i<OUTPUT_COUNT;i++)if(h->outputs[i].proxy==p)h->outputs[i].entered=1;recalc(h);
}
static void surface_leave(void *d,struct wl_surface *s,struct wl_output *p){
    (void)s;VoaWL *h=d;for(int i=0;i<OUTPUT_COUNT;i++)if(h->outputs[i].proxy==p)h->outputs[i].entered=0;recalc(h);
}
static void preferred_scale(void *d,struct wl_surface *s,int32_t scale){(void)s;VoaWL *h=d;h->preferredScale=max_i(1,min_i(8,scale));recalc(h);}
static void preferred_transform(void*d,struct wl_surface*s,uint32_t t){(void)d;(void)s;(void)t;}
static const struct wl_surface_listener surface_listener={.enter=surface_enter,.leave=surface_leave,.preferred_buffer_scale=preferred_scale,.preferred_buffer_transform=preferred_transform};

static void registry_global(void *data,struct wl_registry *r,uint32_t name,const char *interface,uint32_t version){
    VoaWL *h=data;
    if(!strcmp(interface,wl_compositor_interface.name)&&!h->compositor)h->compositor=wl_registry_bind(r,name,&wl_compositor_interface,min_i(version,6));
    else if(!strcmp(interface,wl_subcompositor_interface.name)&&!h->subcompositor)h->subcompositor=wl_registry_bind(r,name,&wl_subcompositor_interface,1);
    else if(!strcmp(interface,wl_shm_interface.name)&&!h->shm)h->shm=wl_registry_bind(r,name,&wl_shm_interface,1);
    else if(!strcmp(interface,xdg_wm_base_interface.name)&&!h->wm){h->wm=wl_registry_bind(r,name,&xdg_wm_base_interface,min_i(version,6));if(h->wm)xdg_wm_base_add_listener(h->wm,&wm_listener,h);}
    else if(!strcmp(interface,wp_viewporter_interface.name)&&!h->viewporter)h->viewporter=wl_registry_bind(r,name,&wp_viewporter_interface,1);
    else if(!strcmp(interface,wp_fractional_scale_manager_v1_interface.name)&&!h->fractionalManager)h->fractionalManager=wl_registry_bind(r,name,&wp_fractional_scale_manager_v1_interface,1);
    else if(!strcmp(interface,zxdg_decoration_manager_v1_interface.name)&&!h->decorationManager)h->decorationManager=wl_registry_bind(r,name,&zxdg_decoration_manager_v1_interface,1);
    else if(!strcmp(interface,wl_data_device_manager_interface.name)&&!h->dataManager){h->dataManager=wl_registry_bind(r,name,&wl_data_device_manager_interface,min_i(version,3));if(h->dataManager)voa_input_data_manager(h->input,h->dataManager);}
    else if(!strcmp(interface,zwp_text_input_manager_v3_interface.name)){if(!voa_ime_bind(voa_input_ime(h->input),r,name))h->failed=1;}
    else if(!strcmp(interface,wl_seat_interface.name)){if(!voa_input_bind(h->input,r,name,version))h->failed=1;}
    else if(!strcmp(interface,wl_output_interface.name)&&version>=2){
        for(int i=0;i<OUTPUT_COUNT;i++)if(!h->outputs[i].proxy){
            Output *o=&h->outputs[i];*o=(Output){.host=h,.name=name,.scale=1};
            o->proxy=wl_registry_bind(r,name,&wl_output_interface,2);
            if(o->proxy)wl_output_add_listener(o->proxy,&output_listener,o);
            break;
        }
    }
}
static void registry_remove(void *data,struct wl_registry *r,uint32_t name){
    (void)r;VoaWL *h=data;
    voa_input_remove(h->input,name);
    for(int i=0;i<OUTPUT_COUNT;i++)if(h->outputs[i].proxy&&h->outputs[i].name==name){
        wl_output_destroy(h->outputs[i].proxy);memset(&h->outputs[i],0,sizeof(Output));recalc(h);break;
    }
}
static const struct wl_registry_listener registry_listener={.global=registry_global,.global_remove=registry_remove};
static void sync_done(void *data,struct wl_callback *cb,uint32_t serial){(void)serial;((VoaWL*)data)->sync_done=1;wl_callback_destroy(cb);}
static const struct wl_callback_listener sync_listener={.done=sync_done};

static void release(Slot *s){if(!s->busy){s->host->failed=1;return;}s->busy=0;s->host->releases++;}
static void buffer_release(void *data,struct wl_buffer *b){(void)b;release(data);}
static const struct wl_buffer_listener buffer_listener={.release=buffer_release};
static void slot_clear(Slot *s){
    if(s->buffer)wl_buffer_destroy(s->buffer);
    if(s->pixels){if(s->host->fixture)free(s->pixels);else munmap(s->pixels,s->bytes);}
    VoaWL *h=s->host;memset(s,0,sizeof(*s));s->host=h;
}
static int slot_allocate(Slot *s,int w,int h){
    if(s->busy)return 0;
    if(s->pixels&&s->w==w&&s->h==h)return 1;
    slot_clear(s);size_t bytes=(size_t)w*h*4;VoaWL *v=s->host;
    if(v->fixture){s->pixels=calloc(1,bytes);if(!s->pixels)return 0;}
    else {
        int fd=memfd_create("voa-wayland-buffer",MFD_CLOEXEC|MFD_ALLOW_SEALING);
        if(fd<0)return 0;
        if(ftruncate(fd,(off_t)bytes)<0){close(fd);return 0;}
        if(fcntl(fd,F_ADD_SEALS,F_SEAL_SHRINK|F_SEAL_GROW|F_SEAL_SEAL)<0){close(fd);return 0;}
        void *map=mmap(NULL,bytes,PROT_READ|PROT_WRITE,MAP_SHARED,fd,0);
        if(map==MAP_FAILED){close(fd);return 0;}
        struct wl_shm_pool *pool=wl_shm_create_pool(v->shm,fd,(int32_t)bytes);
        close(fd);
        if(!pool){munmap(map,bytes);return 0;}
        s->buffer=wl_shm_pool_create_buffer(pool,0,w,h,w*4,WL_SHM_FORMAT_XRGB8888);
        wl_shm_pool_destroy(pool);
        if(!s->buffer){munmap(map,bytes);return 0;}
        if(wl_buffer_add_listener(s->buffer,&buffer_listener,s)<0){wl_buffer_destroy(s->buffer);s->buffer=NULL;munmap(map,bytes);return 0;}
        s->pixels=map;
    }
    s->bytes=bytes;s->w=w;s->h=h;s->valid=0;return 1;
}
static VoaWL *allocate(int w,int h,int fixture){
    if(!ok_size(w,h))return NULL;
    VoaWL *v=calloc(1,sizeof(*v));if(!v)return NULL;
    v->owner=pthread_self();v->pipefd[0]=v->pipefd[1]=-1;v->fixture=fixture;v->lw=w;v->lh=h;v->scale120=120;v->last=-1;v->decorCaps=VOA_DECOR_CAP_MENU|VOA_DECOR_CAP_MAX|VOA_DECOR_CAP_MIN;v->minW=v->minH=1;
    for(int i=0;i<SLOT_COUNT;i++)v->slots[i].host=v;
    v->input=voa_input_new();if(!v->input){free(v);return NULL;}
    v->chrome=voa_decor_new(fixture);if(!v->chrome){voa_input_close(v->input);free(v);return NULL;}
    voa_input_decor(v->input,v->chrome);
    if(fixture)voa_decor_bind(v->chrome,NULL,NULL,NULL,NULL,NULL,NULL,"Voa window");
    if(pipe2(v->pipefd,O_NONBLOCK|O_CLOEXEC)<0){voa_input_close(v->input);voa_decor_close(v->chrome);free(v);return NULL;}
    return v;
}
static void drain_wake(VoaWL *h){
    char buf[128];ssize_t n;
    do{n=read(h->pipefd[0],buf,sizeof(buf));if(n>0)h->woken=1;}while(n>0||(n<0&&errno==EINTR));
}
static int flush(VoaWL *h){
    int r=wl_display_flush(h->display);
    if(r>=0)return 1;
    if(errno==EAGAIN)return 0;
    h->failed=1;return -1;
}
int voa_wl_pump(VoaWL *h,int timeout){
    if(!owner(h)||h->failed||voa_input_failed(h->input))return 0;
    if(timeout<0)timeout=0;
    if(h->fixture){
        struct pollfd p={.fd=h->pipefd[0],.events=POLLIN};
        int n;do{n=poll(&p,1,timeout);}while(n<0&&errno==EINTR);
        if(n<0){h->failed=1;return 0;}if(p.revents&POLLIN)drain_wake(h);return 1;
    }
    while(wl_display_prepare_read(h->display)!=0){
        int dispatched=wl_display_dispatch_pending(h->display);
        if(dispatched<0){h->failed=1;return 0;}
        if(dispatched>0)timeout=0;
        if(h->failed||voa_input_failed(h->input))return 0;
    }
    if(voa_input_pending(h->input))timeout=0;
    timeout=voa_input_timeout(h->input,timeout,now_ms());
    int f=flush(h);
    if(f<0){wl_display_cancel_read(h->display);return 0;}
    struct pollfd p[12]={{.fd=wl_display_get_fd(h->display),.events=POLLIN|(f==0?POLLOUT:0)},{.fd=h->pipefd[0],.events=POLLIN}};
    int extra=voa_input_data_fds(h->input,p+2,10);
    int n=poll(p,(nfds_t)(2+extra),timeout);
    if(n<0){wl_display_cancel_read(h->display);if(errno==EINTR)return 1;h->failed=1;return 0;}
    if(p[0].revents&POLLIN){if(wl_display_read_events(h->display)<0){h->failed=1;return 0;}}
    else wl_display_cancel_read(h->display);
    if(p[0].revents&(POLLERR|POLLHUP|POLLNVAL)){h->failed=1;return 0;}
    if(p[0].revents&POLLOUT&&flush(h)<0)return 0;
    if(p[1].revents&POLLIN)drain_wake(h);
    if(wl_display_dispatch_pending(h->display)<0){h->failed=1;return 0;}
    voa_input_tick(h->input,now_ms());
    return !h->failed&&!voa_input_failed(h->input);
}
static int sync_registry(VoaWL *h){
    struct wl_callback *cb=wl_display_sync(h->display);if(!cb)return 0;
    h->sync_done=0;wl_callback_add_listener(cb,&sync_listener,h);
    int64_t end=now_ms()+3000;
    while(!h->sync_done&&now_ms()<end)if(!voa_wl_pump(h,50))break;
    if(!h->sync_done){wl_callback_destroy(cb);return 0;}
    return 1;
}
VoaWL *voa_wl_open(const char *title,int w,int height){
    VoaWL *h=allocate(w,height,0);if(!h)return NULL;
    h->display=wl_display_connect(NULL);if(!h->display)goto fail;
    h->registry=wl_display_get_registry(h->display);if(!h->registry)goto fail;
    if(wl_registry_add_listener(h->registry,&registry_listener,h)<0||!sync_registry(h))goto fail;
    if(!h->compositor||!h->wm||!h->shm||wl_compositor_get_version(h->compositor)<4)goto fail;
    h->surface=wl_compositor_create_surface(h->compositor);if(!h->surface)goto fail;
    wl_surface_add_listener(h->surface,&surface_listener,h);
    voa_input_surface(h->input,h->surface,h->compositor,h->shm,h->scale120);
    h->xdg=xdg_wm_base_get_xdg_surface(h->wm,h->surface);if(!h->xdg)goto fail;
    xdg_surface_add_listener(h->xdg,&xdg_listener,h);
    h->top=xdg_surface_get_toplevel(h->xdg);if(!h->top)goto fail;
    xdg_toplevel_add_listener(h->top,&top_listener,h);
    xdg_toplevel_set_title(h->top,title);xdg_toplevel_set_app_id(h->top,"voa");
    xdg_toplevel_set_min_size(h->top,1,1);
    h->pendingClientDecor=1; // XDG client chrome if SSD is unavailable/declined.
    (void)voa_decor_bind(h->chrome,h->compositor,h->subcompositor,h->shm,h->viewporter,h->surface,h->top,title);
    if(h->viewporter&&h->fractionalManager){
        h->viewport=wp_viewporter_get_viewport(h->viewporter,h->surface);
        h->fractional=wp_fractional_scale_manager_v1_get_fractional_scale(h->fractionalManager,h->surface);
        if(!h->viewport||!h->fractional)goto fail;
        wp_fractional_scale_v1_add_listener(h->fractional,&fractional_listener,h);
    }
    if(h->decorationManager){
        h->decoration=zxdg_decoration_manager_v1_get_toplevel_decoration(h->decorationManager,h->top);
        if(h->decoration){zxdg_toplevel_decoration_v1_add_listener(h->decoration,&decor_listener,h);const char*mode=getenv("VOA_WAYLAND_DECORATION");zxdg_toplevel_decoration_v1_set_mode(h->decoration,mode&&!strcmp(mode,"client")?ZXDG_TOPLEVEL_DECORATION_V1_MODE_CLIENT_SIDE:ZXDG_TOPLEVEL_DECORATION_V1_MODE_SERVER_SIDE);}
    }
    wl_surface_commit(h->surface);
    int64_t end=now_ms()+3000;
    while(!h->configured&&!h->closing&&now_ms()<end)if(!voa_wl_pump(h,50))goto fail;
    if(!h->configured||h->closing||h->failed||(h->clientDecor&&!h->subcompositor))goto fail;
    return h;
fail:voa_wl_close(h);return NULL;
}
VoaWL *voa_wl_fixture(int w,int h){return allocate(w,h,1);}
void voa_wl_close(VoaWL *h){
    if(!h)return;
    voa_input_close(h->input);h->input=NULL;
    voa_decor_close(h->chrome);h->chrome=NULL;
    for(int i=0;i<SLOT_COUNT;i++)slot_clear(&h->slots[i]);
    if(h->decoration)zxdg_toplevel_decoration_v1_destroy(h->decoration);
    if(h->fractional)wp_fractional_scale_v1_destroy(h->fractional);
    if(h->viewport)wp_viewport_destroy(h->viewport);
    if(h->top)xdg_toplevel_destroy(h->top);
    if(h->xdg)xdg_surface_destroy(h->xdg);
    if(h->surface)wl_surface_destroy(h->surface);
    for(int i=0;i<OUTPUT_COUNT;i++)if(h->outputs[i].proxy)wl_output_destroy(h->outputs[i].proxy);
    if(h->decorationManager)zxdg_decoration_manager_v1_destroy(h->decorationManager);
    if(h->fractionalManager)wp_fractional_scale_manager_v1_destroy(h->fractionalManager);
    if(h->viewporter)wp_viewporter_destroy(h->viewporter);
    if(h->wm)xdg_wm_base_destroy(h->wm);
    if(h->dataManager)wl_data_device_manager_destroy(h->dataManager);
    if(h->shm)wl_shm_destroy(h->shm);
    if(h->subcompositor)wl_subcompositor_destroy(h->subcompositor);
    if(h->compositor)wl_compositor_destroy(h->compositor);
    if(h->registry)wl_registry_destroy(h->registry);
    if(h->display)wl_display_disconnect(h->display);
    if(h->pipefd[0]>=0)close(h->pipefd[0]);
    if(h->pipefd[1]>=0)close(h->pipefd[1]);
    free(h);
}
int voa_wl_metrics(VoaWL *h,VoaWLMetrics *m){
    int w,height;if(!owner(h)||!dimensions(h,&w,&height))return 0;
    *m=(VoaWLMetrics){h->lw,h->lh,w,height,h->scale120,h->refresh,h->suspended,h->configured};return 1;
}
int voa_wl_wake(VoaWL *h){
    char byte=1;ssize_t n;do{n=write(h->pipefd[1],&byte,1);}while(n<0&&errno==EINTR);
    return n==1||(n<0&&(errno==EAGAIN||errno==EWOULDBLOCK));
}
int voa_wl_take_wake(VoaWL *h){int v=h->woken;h->woken=0;return v;}
int voa_wl_changed(VoaWL *h,int consume){int d=h->dirty;if(consume)h->dirty=0;return d;}
int voa_wl_closing(VoaWL *h){return h->closing||h->failed||voa_decor_closing(h->chrome);}
int voa_wl_expose(VoaWL *h){if(!owner(h)||h->failed||h->closing)return 0;h->dirty=1;return 1;}
int voa_wl_resize(VoaWL *h,int w,int height){
    if(!owner(h)||!h->configured||!ok_size(w,height)||!ok_size(pixels(w,h->scale120),pixels(height,h->scale120))||h->closing)return 0;
    // A Wayland compositor controls interactive configure. This requests a
    // client-chosen content size only; it cannot force a compositor resize.
    h->lw=w;h->lh=height;h->dirty=1;return 1;
}
int voa_wl_decor_geometry(VoaWL*h,VoaWLDecorGeometry*g){
    return owner(h)&&voa_decor_geometry(h->clientDecor,h->maximized,h->fullscreen,h->lw,h->lh,h->scale120,h->active,h->decorCaps,g);
}
static int prepare_geometry(VoaWL*h){
    VoaWLDecorGeometry g;
    if(!voa_wl_decor_geometry(h,&g))return VOA_WL_ERROR;
    int ready=voa_decor_reserve(h->chrome,&g);
    if(ready<1)return ready;
    if(h->fixture)return VOA_WL_COMMITTED;
    if(h->viewport){wl_surface_set_buffer_scale(h->surface,1);wp_viewport_set_destination(h->viewport,h->lw,h->lh);}
    else wl_surface_set_buffer_scale(h->surface,h->scale120/120);
    xdg_surface_set_window_geometry(h->xdg,g.window.x,g.window.y,g.window.w,g.window.h);
    return VOA_WL_COMMITTED;
}
static int gpu_present_hook(uintptr_t context,int phase){
    VoaWL*h=(VoaWL*)context;
    if(!owner(h)||h->failed)return 0;
    if(phase==0)return voa_decor_stage(h->chrome);
    voa_decor_presented(h->chrome,phase>0);
    if(phase<0){h->gpuPrepared=0;voa_input_cancel_decor(h->input);}
    return 1;
}
uintptr_t voa_wl_gpu_present_hook(void){return (uintptr_t)gpu_present_hook;}
uintptr_t voa_wl_gpu_present_context(VoaWL*h){return owner(h)?(uintptr_t)h:0;}
int voa_wl_fixture_gpu_present_phase(VoaWL*h,int phase){return owner(h)&&h->fixture&&gpu_present_hook((uintptr_t)h,phase);}
int voa_wl_gpu_handles(VoaWL*h,uintptr_t*d,uintptr_t*s){
    if(!owner(h)||h->fixture||h->failed||h->closing||!h->configured||!h->display||!h->surface)return 0;
    *d=(uintptr_t)h->display;*s=(uintptr_t)h->surface;return 1;
}
int voa_wl_gpu_prepare(VoaWL*h,int w,int height){
    if(!owner(h)||h->failed||h->closing)return VOA_WL_ERROR;
    int dw,dh;if(!dimensions(h,&dw,&dh)||w!=dw||height!=dh||h->suspended)return VOA_WL_BUSY;
    // Double-buffered geometry is committed by vkQueuePresentKHR. Never
    // attach a CPU buffer or commit the surface from this GPU path.
    if(!h->gpuPrepared||h->gpuW!=w||h->gpuH!=height||h->gpuScale!=h->scale120||h->gpuLW!=h->lw||h->gpuLH!=h->lh||h->gpuAck!=h->acked){
        int prepared=prepare_geometry(h);if(prepared!=VOA_WL_COMMITTED)return prepared;
        if(!h->fixture&&flush(h)<0)return VOA_WL_ERROR;
        h->gpuPrepared=1;h->gpuW=w;h->gpuH=height;h->gpuScale=h->scale120;h->gpuLW=h->lw;h->gpuLH=h->lh;h->gpuAck=h->acked;h->gpuStages++;
    }
    return VOA_WL_COMMITTED;
}
int voa_wl_submit(VoaWL *h,const uint32_t *src,int w,int height,const VoaWLRect *rects,int count,int *copied){
    if(copied)*copied=0;
    if(!owner(h)||h->failed||h->closing||!src||!copied||count<1||!rects||!ok_size(w,height))return VOA_WL_ERROR;
    int dw,dh;if(!dimensions(h,&dw,&dh)||w!=dw||height!=dh||h->suspended)return VOA_WL_BUSY;
    VoaWLRect update={0};for(int i=0;i<count;i++){if(!valid_rect(rects[i],w,height))return VOA_WL_ERROR;update=join(update,rects[i]);}
    int index=-1,best=INT_MAX;for(int i=0;i<SLOT_COUNT;i++)if(!h->slots[i].busy){
        Slot *s=&h->slots[i];
        VoaWLRect need=(s->valid&&s->w==w&&s->h==height)?join(s->pending,update):(VoaWLRect){0,0,w,height};
        int cost=need.w*need.h;
        if(cost<best){index=i;best=cost;}
    }
    if(index<0)return VOA_WL_BUSY;
    Slot *s=&h->slots[index];
    if(!slot_allocate(s,w,height)){h->failed=1;return VOA_WL_ERROR;}
    int prepared=prepare_geometry(h);if(prepared!=VOA_WL_COMMITTED)return prepared;
    VoaWLRect copyRect=s->valid?join(s->pending,update):(VoaWLRect){0,0,w,height};
    if(!valid_rect(copyRect,w,height)){h->failed=1;return VOA_WL_ERROR;}
    for(int y=copyRect.y;y<copyRect.y+copyRect.h;y++){
        size_t off=(size_t)y*w+copyRect.x;
        memcpy(s->pixels+off,src+off,(size_t)copyRect.w*4);
    }
    if(!voa_decor_stage(h->chrome)){h->failed=1;return VOA_WL_ERROR;}
    if(!h->fixture){
        wl_surface_attach(h->surface,s->buffer,0,0);
        for(int i=0;i<count;i++)wl_surface_damage_buffer(h->surface,rects[i].x,rects[i].y,rects[i].w,rects[i].h);
        wl_surface_commit(h->surface);
        voa_decor_presented(h->chrome,1);
        if(flush(h)<0)return VOA_WL_ERROR;
    }else voa_decor_presented(h->chrome,1);
    s->busy=1;s->valid=1;s->pending=(VoaWLRect){0};h->gpuPrepared=0;
    for(int i=0;i<SLOT_COUNT;i++)if(i!=index){
        Slot *other=&h->slots[i];
        if(other->w!=w||other->h!=height)other->valid=0;
        else if(other->valid)other->pending=join(other->pending,update);
    }
    h->last=index;*copied=copyRect.w*copyRect.h;h->commits++;h->copied+=(uint64_t)*copied;return VOA_WL_COMMITTED;
}
int voa_wl_read(VoaWL *h,uint32_t *out,int w,int height){
    if(!owner(h)||h->last<0||!out)return 0;
    Slot *s=&h->slots[h->last];if(!s->pixels||s->w!=w||s->h!=height)return 0;
    memcpy(out,s->pixels,s->bytes);return 1;
}
int voa_wl_fixture_configure(VoaWL *h,uint32_t serial,int w,int height,int suspended){
    if(!owner(h)||!h->fixture||!serial||serial==h->acked)return 0;
    configure(h,serial,w,height,suspended);return !h->failed;
}
int voa_wl_fixture_scale(VoaWL *h,int scale){
    if(!owner(h)||!h->fixture||scale<60||scale>960)return 0;
    h->fractionalScale=scale;recalc(h);return !h->failed;
}
int voa_wl_fixture_release(VoaWL *h,int slot){
    if(!owner(h)||!h->fixture||slot<0||slot>=SLOT_COUNT||!h->slots[slot].busy)return 0;
    release(&h->slots[slot]);return !h->failed;
}
int voa_wl_fixture_last_slot(VoaWL *h){return h->fixture?h->last:-1;}
int voa_wl_fixture_busy(VoaWL *h){
    if(!h->fixture)return -1;
    int n=0;for(int i=0;i<SLOT_COUNT;i++)n+=h->slots[i].busy;return n;
}
uint32_t voa_wl_fixture_acked(VoaWL *h){return h->fixture?h->acked:0;}

VoaWLStats voa_wl_stats(VoaWL *h){
    int busy=0;for(int i=0;i<SLOT_COUNT;i++)busy+=h->slots[i].busy;
    return (VoaWLStats){h->commits,h->releases,h->copied,h->gpuStages,busy,h->last};
}

int voa_wl_fixture_read_slot(VoaWL *h,int i,uint32_t *out,int w,int height){
    if(!owner(h)||!h->fixture||!out||i<0||i>=SLOT_COUNT)return 0;
    Slot *s=&h->slots[i];if(!s->pixels||s->w!=w||s->h!=height)return 0;
    memcpy(out,s->pixels,s->bytes);return 1;
}

int voa_wl_input_next(VoaWL *h,int latest,VoaWLInput*out){return owner(h)?voa_input_next(h->input,latest,out):0;}
int voa_wl_input_inject(VoaWL*h,VoaWLInput e,const char*text,size_t len){return owner(h)&&voa_input_inject(h->input,e,text,len);}
int voa_wl_cursor(VoaWL*h,int cursor){return owner(h)&&voa_input_cursor(h->input,cursor);}
int voa_wl_fixture_layout(VoaWL*h,const char*layout,const char*variant){return owner(h)&&h->fixture&&voa_input_fixture_layout(h->input,layout,variant);}
int voa_wl_fixture_mods(VoaWL*h,int shift,int ctrl,int altgr,int group){return owner(h)&&h->fixture&&voa_input_fixture_mods(h->input,shift,ctrl,altgr,group);}
int voa_wl_fixture_key(VoaWL*h,const char*name,int down,int64_t at){return owner(h)&&h->fixture&&voa_input_fixture_key(h->input,name,down,at);}
int voa_wl_fixture_input_pointer(VoaWL*h,int kind,int type,uint64_t id,double x,double y){return owner(h)&&h->fixture&&voa_input_fixture_pointer(h->input,kind,type,id,x,y);}
void voa_wl_fixture_repeat(VoaWL*h,int rate,int delay){if(owner(h)&&h->fixture)voa_input_fixture_repeat(h->input,rate,delay);}
void voa_wl_fixture_tick(VoaWL*h,int64_t now){if(owner(h)&&h->fixture)voa_input_tick(h->input,now);}
int voa_wl_fixture_wheel(VoaWL*h,double x,double y,double axis,int32_t discrete,int32_t value120){return owner(h)&&h->fixture&&voa_input_fixture_wheel(h->input,x,y,axis,discrete,value120);}

void voa_wl_fixture_touch_cancel(VoaWL*h){if(owner(h)&&h->fixture)voa_input_fixture_touch_cancel(h->input);}

int voa_wl_clipboard(VoaWL*h,uint64_t id,int write,const char*text,size_t size){return owner(h)&&voa_input_clipboard(h->input,id,write,text,size,now_ms());}
void voa_wl_fixture_data_enable(VoaWL*h){if(owner(h)&&h->fixture)voa_input_fixture_data_enable(h->input);}
void voa_wl_fixture_data_focus(VoaWL*h,int focused){if(owner(h)&&h->fixture)voa_input_fixture_data_focus(h->input,focused);}
void voa_wl_fixture_data_serial(VoaWL*h,uint32_t serial,int64_t at){if(owner(h)&&h->fixture)voa_input_fixture_data_serial(h->input,serial,at);}
int voa_wl_fixture_data_request(VoaWL*h,uint64_t id,int write,const char*text,size_t size,int64_t at){return owner(h)&&h->fixture&&voa_input_clipboard(h->input,id,write,text,size,at);}
int voa_wl_fixture_data_confirm(VoaWL*h,int mode){return owner(h)&&h->fixture&&voa_input_fixture_data_confirm(h->input,mode);}
int voa_wl_fixture_data_read(VoaWL*h,uint64_t id,int64_t at){return owner(h)&&h->fixture?voa_input_fixture_data_read(h->input,id,at):-1;}
int voa_wl_fixture_data_send(VoaWL*h,int64_t at){return owner(h)&&h->fixture?voa_input_fixture_data_send(h->input,at):-1;}

int voa_wl_drop_zones(VoaWL*h,const VoaWLDropZone*z,size_t n){return owner(h)&&!h->closing&&!h->failed&&voa_input_drop_zones(h->input,z,n);}
int voa_wl_drop_ack(VoaWL*h,uint64_t serial,int accepted){return owner(h)&&voa_input_drop_ack(h->input,serial,accepted);}
int voa_wl_fixture_drop_enter(VoaWL*h,int formats,int copy,double x,double y){return owner(h)&&h->fixture?voa_input_fixture_drop_enter(h->input,formats,copy,x,y):0;}
int voa_wl_fixture_drop_begin(VoaWL*h,int64_t at){return owner(h)&&h->fixture?voa_input_fixture_drop_begin(h->input,at):-1;}
void voa_wl_fixture_drop_leave(VoaWL*h){if(owner(h)&&h->fixture)voa_input_fixture_drop_leave(h->input);}
uint64_t voa_wl_fixture_drop_finished(VoaWL*h){return owner(h)&&h->fixture?voa_input_fixture_drop_finished(h->input):0;}

int voa_wl_ime_focus(VoaWL*h,uint64_t session,uint64_t generation,int x,int y,int w,int height,const char*t,size_t len,int offered,int cursor,int anchor){
    return owner(h)&&voa_ime_focus(voa_input_ime(h->input),session,generation,x,y,w,height,t,len,offered,cursor,anchor);
}
void voa_wl_ime_ready(VoaWL*h){if(owner(h))voa_ime_ready(voa_input_ime(h->input));}
void voa_wl_fixture_ime(VoaWL*h,int op){if(owner(h)&&h->fixture)voa_ime_fixture(voa_input_ime(h->input),op);}
void voa_wl_fixture_ime_preedit(VoaWL*h,const char*t,int a,int b){if(owner(h)&&h->fixture)voa_ime_fixture_preedit(voa_input_ime(h->input),t,a,b);}
void voa_wl_fixture_ime_commit(VoaWL*h,const char*t){if(owner(h)&&h->fixture)voa_ime_fixture_commit(voa_input_ime(h->input),t);}
void voa_wl_fixture_ime_delete(VoaWL*h,uint32_t a,uint32_t b){if(owner(h)&&h->fixture)voa_ime_fixture_delete(voa_input_ime(h->input),a,b);}
void voa_wl_fixture_ime_done(VoaWL*h,uint32_t serial){if(owner(h)&&h->fixture)voa_ime_fixture_done(voa_input_ime(h->input),serial);}
VoaWLIMEStats voa_wl_ime_stats(VoaWL*h){return owner(h)&&h->fixture?voa_ime_stats(voa_input_ime(h->input)):(VoaWLIMEStats){0};}

int voa_wl_fixture_decor_configure(VoaWL*h,uint32_t serial,int client,int max,int full,int active,int w,int height){
    if(!owner(h)||!h->fixture||!serial||serial==h->acked)return 0;
    h->clientDecor=client;h->maximized=max;h->fullscreen=full;h->active=active;
    voa_decor_content_size(client,max,full,&w,&height);configure(h,serial,w,height,0);return !h->failed;
}
int voa_wl_fixture_decor_hit(VoaWL*h,int part,double x,double y,int*edge){return owner(h)&&h->fixture?voa_decor_hit(h->chrome,part,x,y,edge):0;}
void voa_wl_fixture_decor_press(VoaWL*h,uint32_t serial,int part,double x,double y,uint32_t time,int right,int touch){if(owner(h)&&h->fixture)voa_decor_press(h->chrome,NULL,serial,part,x,y,time,right,touch);}
void voa_wl_fixture_decor_release_press(VoaWL*h,int part,double x,double y,int touch){if(owner(h)&&h->fixture)voa_decor_release_press(h->chrome,part,x,y,touch);}
void voa_wl_fixture_decor_cancel(VoaWL*h,int touch){if(owner(h)&&h->fixture)voa_decor_cancel(h->chrome,touch);}
VoaWLDecorStats voa_wl_decor_stats(VoaWL*h){return owner(h)?voa_decor_stats(h->chrome):(VoaWLDecorStats){0};}
int voa_wl_fixture_decor_release(VoaWL*h,int part,int slot){return owner(h)&&h->fixture&&voa_decor_fixture_release(h->chrome,part,slot);}
int voa_wl_fixture_decor_pixel(VoaWL*h,int part,int x,int y,uint32_t*pixel){return owner(h)&&h->fixture&&voa_decor_fixture_pixel(h->chrome,part,x,y,pixel);}

void voa_wl_fixture_decor_caps(VoaWL*h,int caps){if(owner(h)&&h->fixture){h->decorCaps=caps;h->dirty=1;h->gpuPrepared=0;}}
