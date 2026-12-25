//go:build linux && nativewayland

#define _GNU_SOURCE
#include "decor.h"
/* Same stable Cairo ABI declarations as the main native glyph pipeline. */
typedef struct _cairo cairo_t;
typedef struct _cairo_surface cairo_surface_t;
enum { VOA_CAIRO_FORMAT_RGB24=1 };
extern cairo_surface_t *cairo_image_surface_create_for_data(unsigned char*,int,int,int,int);
extern cairo_t *cairo_create(cairo_surface_t*);
extern void cairo_set_source_rgb(cairo_t*,double,double,double);
extern void cairo_move_to(cairo_t*,double,double);
extern void cairo_destroy(cairo_t*);
extern void cairo_surface_flush(cairo_surface_t*);
extern void cairo_surface_destroy(cairo_surface_t*);

#include <fcntl.h>
#include <math.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>
/* Existing Voa font-shaping stack, used only for title glyphs. All decoration
 * geometry and icons are painted by the native pixel routines below. */
typedef struct _PangoLayout PangoLayout;
typedef struct _PangoFontDescription PangoFontDescription;
extern PangoLayout *pango_cairo_create_layout(cairo_t*);
extern void pango_cairo_show_layout(cairo_t*,PangoLayout*);
extern PangoFontDescription *pango_font_description_new(void);
extern void pango_font_description_set_family(PangoFontDescription*,const char*);
extern void pango_font_description_set_absolute_size(PangoFontDescription*,double);
extern void pango_font_description_free(PangoFontDescription*);
extern void pango_layout_set_font_description(PangoLayout*,const PangoFontDescription*);
extern void pango_layout_set_text(PangoLayout*,const char*,int);
extern void pango_layout_set_width(PangoLayout*,int);
extern void pango_layout_set_ellipsize(PangoLayout*,int);
extern void pango_layout_set_single_paragraph_mode(PangoLayout*,int);
extern void pango_layout_get_pixel_size(PangoLayout*,int*,int*);
extern void g_object_unref(void*);

#define SLOTS 3
#define TITLE 34
#define BORDER 6
#define BUTTON 34
#define MAX_PART_PIXELS (16u<<20)

typedef struct DecorSlot DecorSlot;
typedef struct DecorPart DecorPart;
struct DecorSlot {
    VoaWLDecor *owner;
    struct wl_buffer *buffer;
    uint32_t *pixels;
    size_t bytes;
    int w,h,busy;
};
struct DecorPart {
    struct wl_surface *surface;
    struct wl_subsurface *sub;
    struct wp_viewport *viewport;
    DecorSlot slots[SLOTS];
    int last,reserved;
};
struct VoaWLDecor {
    int fixture,close,staged,haveCommitted,haveReserve,failed;
    struct wl_compositor *compositor;
    struct wl_subcompositor *subcompositor;
    struct wl_shm *shm;
    struct wp_viewporter *viewporter;
    struct wl_surface *parent;
    struct xdg_toplevel *top;
    char title[512];
    VoaWLDecorGeometry requested,committed;
    DecorPart parts[VOA_DECOR_PARTS];
    int pressed[2],pressedPart[2],lastAction,lastEdge;
    uint32_t lastTitlePress;
    double lastTitleX,lastTitleY;
    int titleClick;
    uint64_t reservations,stages,commits,releases,actions;
};
static int min_i(int a,int b){return a<b?a:b;}
static int max_i(int a,int b){return a>b?a:b;}
static int pixels(int n,int scale){return (int)(((int64_t)n*scale+60)/120);}
static int nonempty(VoaWLDecorRect r){return r.w>0&&r.h>0;}
void voa_decor_content_size(int client,int max,int full,int *w,int *h){
    if(!client||full)return;
    int b=max?0:BORDER;
    if(*w>0)*w=max_i(1,*w-2*b);
    if(*h>0)*h=max_i(1,*h-TITLE-b);
}
int voa_decor_geometry(int client,int max,int full,int w,int h,int scale,int active,int caps,VoaWLDecorGeometry*g){
    if(!g||w<1||h<1||w>16384||h>16384||scale<60||scale>960)return 0;
    memset(g,0,sizeof(*g));
    g->client=client;g->maximized=max;g->fullscreen=full;g->w=w;g->h=h;g->scale=scale;g->active=active;g->caps=caps;
    g->border=client&&!full&&!max?BORDER:0;g->title=client&&!full?TITLE:0;
    int b=g->border,t=g->title;
    g->window=(VoaWLDecorRect){-b,-t,w+2*b,h+t+b};
    if(t)g->part[VOA_DECOR_TITLE]=(VoaWLDecorRect){-b,-t,w+2*b,t};
    if(b){
        g->part[VOA_DECOR_LEFT]=(VoaWLDecorRect){-b,0,b,h};
        g->part[VOA_DECOR_RIGHT]=(VoaWLDecorRect){w,0,b,h};
        g->part[VOA_DECOR_BOTTOM]=(VoaWLDecorRect){-b,h,w+2*b,b};
    }
    return 1;
}
static void slot_release(DecorSlot*s){if(!s->busy){s->owner->failed=1;return;}s->busy=0;s->owner->releases++;}
static void buffer_release(void*d,struct wl_buffer*b){(void)b;slot_release(d);}
static const struct wl_buffer_listener listener={.release=buffer_release};
static void slot_clear(DecorSlot*s){
    if(s->buffer)wl_buffer_destroy(s->buffer);
    if(s->pixels){if(s->owner->fixture)free(s->pixels);else munmap(s->pixels,s->bytes);}
    VoaWLDecor*d=s->owner;memset(s,0,sizeof(*s));s->owner=d;
}
static int slot_allocate(DecorSlot*s,int w,int h){
    if(s->busy||w<1||h<1||(uint64_t)w*h>MAX_PART_PIXELS)return 0;
    if(s->pixels&&s->w==w&&s->h==h)return 1;
    slot_clear(s);VoaWLDecor*d=s->owner;size_t bytes=(size_t)w*h*4;
    if(d->fixture){s->pixels=calloc(1,bytes);if(!s->pixels)return 0;}
    else {
        int fd=memfd_create("voa-decoration",MFD_CLOEXEC|MFD_ALLOW_SEALING);
        if(fd<0)return 0;
        if(ftruncate(fd,(off_t)bytes)<0||fcntl(fd,F_ADD_SEALS,F_SEAL_SHRINK|F_SEAL_GROW|F_SEAL_SEAL)<0){close(fd);return 0;}
        void *mem=mmap(NULL,bytes,PROT_READ|PROT_WRITE,MAP_SHARED,fd,0);
        if(mem==MAP_FAILED){close(fd);return 0;}
        struct wl_shm_pool*p=wl_shm_create_pool(d->shm,fd,(int32_t)bytes);close(fd);
        if(!p){munmap(mem,bytes);return 0;}
        s->buffer=wl_shm_pool_create_buffer(p,0,w,h,w*4,WL_SHM_FORMAT_XRGB8888);wl_shm_pool_destroy(p);
        if(!s->buffer||wl_buffer_add_listener(s->buffer,&listener,s)<0){
            if(s->buffer)wl_buffer_destroy(s->buffer);
            s->buffer=NULL;munmap(mem,bytes);return 0;
        }
        s->pixels=mem;
    }
    s->bytes=bytes;s->w=w;s->h=h;return 1;
}
static void part_clear(DecorPart*p){
    if(p->viewport)wp_viewport_destroy(p->viewport);
    if(p->sub)wl_subsurface_destroy(p->sub);
    if(p->surface)wl_surface_destroy(p->surface);
    p->viewport=NULL;p->sub=NULL;p->surface=NULL;
    for(int i=0;i<SLOTS;i++)slot_clear(&p->slots[i]);
    p->reserved=p->last=-1;
}
VoaWLDecor *voa_decor_new(int fixture){
    VoaWLDecor*d=calloc(1,sizeof(*d));if(!d)return NULL;d->fixture=fixture;
    for(int i=0;i<VOA_DECOR_PARTS;i++){
        d->parts[i].reserved=d->parts[i].last=-1;
        for(int j=0;j<SLOTS;j++)d->parts[i].slots[j].owner=d;
    }
    return d;
}
void voa_decor_close(VoaWLDecor*d){if(!d)return;for(int i=0;i<VOA_DECOR_PARTS;i++)part_clear(&d->parts[i]);free(d);}
int voa_decor_bind(VoaWLDecor*d,struct wl_compositor*c,struct wl_subcompositor*sub,struct wl_shm*shm,struct wp_viewporter*vp,struct wl_surface*parent,struct xdg_toplevel*top,const char*title){
    d->compositor=c;d->subcompositor=sub;d->shm=shm;d->viewporter=vp;d->parent=parent;d->top=top;
    // Bounded, valid UTF-8 prefix; the original title still belongs to XDG.
    size_t n=title?strnlen(title,sizeof(d->title)-1):0;
    while(n&&title&&((unsigned char)title[n]&0xc0)==0x80)n--;
    if(n)memcpy(d->title,title,n);
    d->title[n]=0;
    return d->fixture||(c&&sub&&shm&&parent&&top);
}
static int create_part(VoaWLDecor*d,DecorPart*p){
    if(d->fixture||p->surface)return 1;
    if(!d->subcompositor||!d->parent)return 0;
    p->surface=wl_compositor_create_surface(d->compositor);
    if(!p->surface)return 0;
    p->sub=wl_subcompositor_get_subsurface(d->subcompositor,p->surface,d->parent);
    if(!p->sub){part_clear(p);return 0;}
    if(d->viewporter){p->viewport=wp_viewporter_get_viewport(d->viewporter,p->surface);if(!p->viewport){part_clear(p);return 0;}}
    // Default synchronization makes the entire frame one parent transaction.
    wl_subsurface_set_sync(p->sub);
    return 1;
}
static void rectangle(DecorSlot*s,int x,int y,int w,int h,uint32_t color){
    for(int py=max_i(0,y);py<min_i(s->h,y+h);py++)
        for(int px=max_i(0,x);px<min_i(s->w,x+w);px++)s->pixels[(size_t)py*s->w+px]=color;
}
static uint32_t mix(uint32_t bg,uint32_t fg,double a){
    if(a<=0)return bg;
    if(a>=1)return fg;
    uint32_t c=0xff000000;
    for(int shift=0;shift<24;shift+=8){
        double v=((bg>>shift)&255)*(1-a)+((fg>>shift)&255)*a;
        c|=(uint32_t)(v+.5)<<shift;
    }
    return c;
}
static void line(DecorSlot*s,double x0,double y0,double x1,double y1,double width,uint32_t color){
    double dx=x1-x0,dy=y1-y0,l2=dx*dx+dy*dy,r=width/2;
    int left=max_i(0,(int)floor(fmin(x0,x1)-r-1)),right=min_i(s->w,(int)ceil(fmax(x0,x1)+r+1));
    int top=max_i(0,(int)floor(fmin(y0,y1)-r-1)),bottom=min_i(s->h,(int)ceil(fmax(y0,y1)+r+1));
    for(int y=top;y<bottom;y++)for(int x=left;x<right;x++){
        double t=l2?((x+.5-x0)*dx+(y+.5-y0)*dy)/l2:0;
        t=fmax(0,fmin(1,t));double d=hypot(x+.5-x0-t*dx,y+.5-y0-t*dy);
        double coverage=fmax(0,fmin(1,r+.5-d));
        size_t i=(size_t)y*s->w+x;s->pixels[i]=mix(s->pixels[i],color,coverage);
    }
}
static int controls(const VoaWLDecorGeometry*g,int buttons[3]){
    int n=g->w+2*g->border,count=1;buttons[0]=VOA_DECOR_CLOSE;
    if((g->caps&VOA_DECOR_CAP_MAX)&&n>=2*BUTTON+2*g->border)buttons[count++]=VOA_DECOR_MAX;
    if((g->caps&VOA_DECOR_CAP_MIN)&&n>=(count+1)*BUTTON+2*g->border)buttons[count++]=VOA_DECOR_MIN;
    return count;
}
static void paint(VoaWLDecor*d,DecorSlot*s,const VoaWLDecorGeometry*g,int part){
    const uint32_t border=0xffd4d4d8,bg=g->active?0xfff4f4f5:0xffe4e4e7,ink=0xff18181b;
    rectangle(s,0,0,s->w,s->h,part==VOA_DECOR_TITLE?bg:border);
    if(part!=VOA_DECOR_TITLE)return;
    double scale=(double)s->h/g->title;
    int n=g->w+2*g->border;
    double cy=s->h/2.0;
    int ids[3],buttons=controls(g,ids);
    for(int i=0;i<buttons;i++){
        double cx=(n-g->border-BUTTON*(i+.5))*((double)s->w/n),r=4.5*scale,stroke=fmax(1,1.35*scale);
        if(ids[i]==VOA_DECOR_CLOSE){line(s,cx-r,cy-r,cx+r,cy+r,stroke,ink);line(s,cx+r,cy-r,cx-r,cy+r,stroke,ink);}
        if(ids[i]==VOA_DECOR_MAX){
            if(g->maximized){line(s,cx-r+2*scale,cy-r-2*scale,cx+r+2*scale,cy-r-2*scale,stroke,ink);line(s,cx+r+2*scale,cy-r-2*scale,cx+r+2*scale,cy+r-2*scale,stroke,ink);}
            line(s,cx-r,cy-r,cx+r,cy-r,stroke,ink);line(s,cx+r,cy-r,cx+r,cy+r,stroke,ink);
            line(s,cx+r,cy+r,cx-r,cy+r,stroke,ink);line(s,cx-r,cy+r,cx-r,cy-r,stroke,ink);
        }
        if(ids[i]==VOA_DECOR_MIN)line(s,cx-r,cy,cx+r,cy,stroke,ink);
    }
    // Only font glyph rasterization uses the existing Cairo/Pango stack.
    int titleW=(int)((n-g->border-12-buttons*BUTTON)*((double)s->w/n));
    if(titleW>16&&d->title[0]){
        cairo_surface_t*surface=cairo_image_surface_create_for_data((unsigned char*)s->pixels,VOA_CAIRO_FORMAT_RGB24,s->w,s->h,s->w*4);
        cairo_t*cr=cairo_create(surface);
        PangoLayout*layout=pango_cairo_create_layout(cr);
        PangoFontDescription*font=pango_font_description_new();
        if(layout&&font){
            pango_font_description_set_family(font,"Sans");
            pango_font_description_set_absolute_size(font,13*scale*1024);
            pango_layout_set_font_description(layout,font);
            pango_layout_set_text(layout,d->title,-1);pango_layout_set_single_paragraph_mode(layout,1);
            pango_layout_set_width(layout,titleW*1024);pango_layout_set_ellipsize(layout,3);
            int width,height;pango_layout_get_pixel_size(layout,&width,&height);
            (void)width;cairo_set_source_rgb(cr,.095,.095,.106);
            cairo_move_to(cr,(g->border+10)*scale,(s->h-height)/2.0);
            pango_cairo_show_layout(cr,layout);
        }
        if(font)pango_font_description_free(font);
        if(layout)g_object_unref(layout);
        cairo_destroy(cr);cairo_surface_flush(surface);cairo_surface_destroy(surface);
    }
    rectangle(s,0,s->h-max_i(1,(int)scale),s->w,max_i(1,(int)scale),border);
}
static int same_geometry(const VoaWLDecorGeometry*a,const VoaWLDecorGeometry*b){
    return a->client==b->client&&a->maximized==b->maximized&&a->fullscreen==b->fullscreen&&a->w==b->w&&a->h==b->h&&a->scale==b->scale&&a->active==b->active&&a->caps==b->caps;
}
// A move or one-axis resize may reposition a part without repainting it.
// The compositor retains its last committed child buffer; never require a
// free slot just to move an unchanged child.
static int part_unchanged(const VoaWLDecorGeometry*a,const VoaWLDecorGeometry*b,int part){
    VoaWLDecorRect x=a->part[part],y=b->part[part];
    if(!nonempty(x)||!nonempty(y)||x.w!=y.w||x.h!=y.h||a->scale!=b->scale)return 0;
    if(part==VOA_DECOR_TITLE)
        return a->active==b->active&&a->maximized==b->maximized&&a->border==b->border&&a->caps==b->caps;
    return 1;
}
int voa_decor_reserve(VoaWLDecor*d,const VoaWLDecorGeometry*g){
    if(!d||!g||d->failed||d->staged)return -1;
    if(d->haveReserve&&same_geometry(&d->requested,g))return 1;
    d->haveReserve=0;
    for(int i=0;i<VOA_DECOR_PARTS;i++)d->parts[i].reserved=-1;
    if(d->haveCommitted&&same_geometry(&d->committed,g))return 1;
    // Reserve every changed part before drawing or committing any surface.
    for(int i=0;i<VOA_DECOR_PARTS;i++){
        VoaWLDecorRect r=g->part[i];
        if(!nonempty(r))continue;
        DecorPart*p=&d->parts[i];
        if(d->haveCommitted&&part_unchanged(&d->committed,g,i)){p->reserved=-2;continue;}
        if(!create_part(d,p))return -1;
        int w=max_i(1,pixels(r.w,g->scale)),h=max_i(1,pixels(r.h,g->scale));
        if(!p->viewport&&!d->fixture){int factor=max_i(1,g->scale/120);w=r.w*factor;h=r.h*factor;}
        int found=-1;
        for(int j=0;j<SLOTS;j++)if(!p->slots[j].busy){found=j;if(p->slots[j].w==w&&p->slots[j].h==h)break;}
        if(found<0)return 0;
        if(!slot_allocate(&p->slots[found],w,h))return -1;
        p->reserved=found;
    }
    d->requested=*g;
    for(int i=0;i<VOA_DECOR_PARTS;i++){
        DecorPart*p=&d->parts[i];if(p->reserved>=0)paint(d,&p->slots[p->reserved],g,i);
    }
    d->haveReserve=1;d->reservations++;return 1;
}
int voa_decor_stage(VoaWLDecor*d){
    if(!d||d->failed||d->staged)return 0;
    if(!d->haveReserve)return 1;
    for(int i=0;i<VOA_DECOR_PARTS;i++){
        DecorPart*p=&d->parts[i];VoaWLDecorRect r=d->requested.part[i];
        if(p->reserved==-2){if(p->sub)wl_subsurface_set_position(p->sub,r.x,r.y);continue;}
        if(p->reserved<0){
            if(p->surface){wl_surface_attach(p->surface,NULL,0,0);wl_surface_commit(p->surface);}
            continue;
        }
        DecorSlot*s=&p->slots[p->reserved];
        if(s->busy)return 0; // preflight guarantees this on the owner thread.
        if(p->surface){
            wl_subsurface_set_position(p->sub,r.x,r.y);
            if(p->viewport){wl_surface_set_buffer_scale(p->surface,1);wp_viewport_set_destination(p->viewport,r.w,r.h);}
            else wl_surface_set_buffer_scale(p->surface,max_i(1,d->requested.scale/120));
            wl_surface_attach(p->surface,s->buffer,0,0);
            wl_surface_damage_buffer(p->surface,0,0,s->w,s->h);wl_surface_commit(p->surface);
        }
        s->busy=1;
    }
    d->staged=1;d->stages++;return 1;
}
void voa_decor_presented(VoaWLDecor*d,int success){
    if(!d||!d->staged)return;
    if(success){
        if(d->haveCommitted&&!same_geometry(&d->committed,&d->requested)){voa_decor_cancel(d,0);voa_decor_cancel(d,1);}
        d->committed=d->requested;d->haveCommitted=1;d->commits++;
        for(int i=0;i<VOA_DECOR_PARTS;i++)if(d->parts[i].reserved!=-2)d->parts[i].last=d->parts[i].reserved;
    }else {
        // WSI failed after the late staging boundary. Destroy the old child
        // roles rather than ever rewrite a compositor-owned/cached buffer.
        // The next reserve creates fresh roles and buffer ownership.
        for(int i=0;i<VOA_DECOR_PARTS;i++)part_clear(&d->parts[i]);
        d->haveCommitted=0;
        voa_decor_cancel(d,0);voa_decor_cancel(d,1);
    }
    for(int i=0;i<VOA_DECOR_PARTS;i++)d->parts[i].reserved=-1;
    d->haveReserve=d->staged=0;
}
int voa_decor_part(VoaWLDecor*d,struct wl_surface*s){
    if(!d||!s||!d->haveCommitted)return -1;
    for(int i=0;i<VOA_DECOR_PARTS;i++)if(d->parts[i].surface==s&&nonempty(d->committed.part[i]))return i;
    return -1;
}
int voa_decor_hit(VoaWLDecor*d,int part,double x,double y,int*edge){
    *edge=0;
    if(!d||!d->haveCommitted||part<0||part>=VOA_DECOR_PARTS||!isfinite(x)||!isfinite(y))return VOA_DECOR_NONE;
    VoaWLDecorGeometry*g=&d->committed;VoaWLDecorRect r=g->part[part];
    if(!nonempty(r)||x<0||y<0||x>=r.w||y>=r.h)return VOA_DECOR_NONE;
    int b=g->border;
    if(b){
        if(part==VOA_DECOR_LEFT){*edge=XDG_TOPLEVEL_RESIZE_EDGE_LEFT;return VOA_DECOR_RESIZE;}
        if(part==VOA_DECOR_RIGHT){*edge=XDG_TOPLEVEL_RESIZE_EDGE_RIGHT;return VOA_DECOR_RESIZE;}
        if(part==VOA_DECOR_BOTTOM){
            *edge=x<b?XDG_TOPLEVEL_RESIZE_EDGE_BOTTOM_LEFT:x>=r.w-b?XDG_TOPLEVEL_RESIZE_EDGE_BOTTOM_RIGHT:XDG_TOPLEVEL_RESIZE_EDGE_BOTTOM;
            return VOA_DECOR_RESIZE;
        }
        if(y<b||x<b||x>=r.w-b){
            *edge=y<b?(x<b?XDG_TOPLEVEL_RESIZE_EDGE_TOP_LEFT:x>=r.w-b?XDG_TOPLEVEL_RESIZE_EDGE_TOP_RIGHT:XDG_TOPLEVEL_RESIZE_EDGE_TOP):
                (x<b?XDG_TOPLEVEL_RESIZE_EDGE_LEFT:XDG_TOPLEVEL_RESIZE_EDGE_RIGHT);
            return VOA_DECOR_RESIZE;
        }
    }
    if(part!=VOA_DECOR_TITLE)return VOA_DECOR_NONE;
    double fromRight=r.w-b-x;
    int ids[3],n=controls(g,ids);
    for(int i=0;i<n;i++)if(fromRight<=(i+1)*BUTTON)return ids[i];
    return VOA_DECOR_MOVE;
}
int voa_decor_cursor(VoaWLDecor*d,int part,double x,double y){
    int edge,action=voa_decor_hit(d,part,x,y,&edge);if(action!=VOA_DECOR_RESIZE)return 0;
    if(edge==XDG_TOPLEVEL_RESIZE_EDGE_TOP_LEFT||edge==XDG_TOPLEVEL_RESIZE_EDGE_BOTTOM_RIGHT)return 5;
    if(edge==XDG_TOPLEVEL_RESIZE_EDGE_TOP_RIGHT||edge==XDG_TOPLEVEL_RESIZE_EDGE_BOTTOM_LEFT)return 6;
    return edge==XDG_TOPLEVEL_RESIZE_EDGE_LEFT||edge==XDG_TOPLEVEL_RESIZE_EDGE_RIGHT?7:8;
}
static void action(VoaWLDecor*d,struct wl_seat*seat,uint32_t serial,int part,double x,double y,int kind,int edge){
    d->lastAction=kind;d->lastEdge=edge;d->actions++;
    if(kind==VOA_DECOR_CLOSE){d->close=1;return;}
    if(!d->top)return;
    if(kind==VOA_DECOR_MOVE&&seat&&serial)xdg_toplevel_move(d->top,seat,serial);
    else if(kind==VOA_DECOR_RESIZE&&seat&&serial)xdg_toplevel_resize(d->top,seat,serial,(uint32_t)edge);
    else if(kind==VOA_DECOR_MAX){if(d->committed.maximized)xdg_toplevel_unset_maximized(d->top);else xdg_toplevel_set_maximized(d->top);}
    else if(kind==VOA_DECOR_MIN)xdg_toplevel_set_minimized(d->top);
    else if(kind==VOA_DECOR_MENU&&seat&&serial){
        VoaWLDecorRect r=d->committed.part[part];
        xdg_toplevel_show_window_menu(d->top,seat,serial,r.x+(int)x,r.y+(int)y);
    }
}
void voa_decor_press(VoaWLDecor*d,struct wl_seat*seat,uint32_t serial,int part,double x,double y,uint32_t time,int right,int touch){
    if(!d||!serial||(!d->fixture&&!seat)||touch<0||touch>1)return;
    int edge,kind=voa_decor_hit(d,part,x,y,&edge);if(!kind)return;
    d->pressed[touch]=0;
    if(right){if(part==VOA_DECOR_TITLE&&(d->committed.caps&VOA_DECOR_CAP_MENU))action(d,seat,serial,part,x,y,VOA_DECOR_MENU,0);return;}
    if(kind==VOA_DECOR_MOVE){
        if(!touch&&(d->committed.caps&VOA_DECOR_CAP_MAX)&&d->titleClick&&(uint32_t)(time-d->lastTitlePress)<=350&&fabs(x-d->lastTitleX)<=4&&fabs(y-d->lastTitleY)<=4){
            d->titleClick=0;action(d,seat,serial,part,x,y,VOA_DECOR_MAX,0);return;
        }
        d->titleClick=!touch;d->lastTitlePress=time;d->lastTitleX=x;d->lastTitleY=y;
        action(d,seat,serial,part,x,y,kind,edge);return;
    }
    d->titleClick=0;
    if(kind==VOA_DECOR_RESIZE){action(d,seat,serial,part,x,y,kind,edge);return;}
    d->pressed[touch]=kind;d->pressedPart[touch]=part;
}
void voa_decor_release_press(VoaWLDecor*d,int part,double x,double y,int touch){
    if(!d||touch<0||touch>1)return;
    int pressed=d->pressed[touch];d->pressed[touch]=0;
    if(!pressed||part!=d->pressedPart[touch])return;
    int edge,kind=voa_decor_hit(d,part,x,y,&edge);
    if(kind==pressed)action(d,NULL,0,part,x,y,kind,0);
}
void voa_decor_cancel(VoaWLDecor*d,int touch){if(d&&touch>=0&&touch<=1)d->pressed[touch]=0;}
int voa_decor_closing(VoaWLDecor*d){return d&&d->close;}
VoaWLDecorStats voa_decor_stats(VoaWLDecor*d){
    int busy=0,reserved=0;
    for(int i=0;i<VOA_DECOR_PARTS;i++){
        DecorPart*p=&d->parts[i];
        if(p->reserved>=0)reserved++;
        for(int j=0;j<SLOTS;j++)busy+=p->slots[j].busy;
    }
    return (VoaWLDecorStats){d->reservations,d->stages,d->commits,d->releases,d->actions,busy,reserved,d->lastAction,d->lastEdge,d->close};
}
int voa_decor_fixture_release(VoaWLDecor*d,int part,int slot){
    if(!d||!d->fixture||part<0||part>=VOA_DECOR_PARTS||slot<0||slot>=SLOTS||!d->parts[part].slots[slot].busy)return 0;
    slot_release(&d->parts[part].slots[slot]);return 1;
}
int voa_decor_fixture_pixel(VoaWLDecor*d,int part,int x,int y,uint32_t*out){
    if(!d||!d->fixture||part<0||part>=VOA_DECOR_PARTS||!out)return 0;
    DecorPart*p=&d->parts[part];if(p->last<0)return 0;
    DecorSlot*s=&p->slots[p->last];if(x<0||y<0||x>=s->w||y>=s->h)return 0;
    *out=s->pixels[(size_t)y*s->w+x];return 1;
}
