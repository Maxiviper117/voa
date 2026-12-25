#ifndef VOA_WAYLAND_DECOR_H
#define VOA_WAYLAND_DECOR_H
#include <stdint.h>
#include <stddef.h>
#include <wayland-client.h>
#include "xdg-shell-client-protocol.h"
#include "viewporter-client-protocol.h"
typedef struct VoaWLDecor VoaWLDecor;
typedef struct {int x,y,w,h;} VoaWLDecorRect;
enum { VOA_DECOR_TITLE=0, VOA_DECOR_LEFT=1, VOA_DECOR_RIGHT=2, VOA_DECOR_BOTTOM=3, VOA_DECOR_PARTS=4 };
enum { VOA_DECOR_CAP_MENU=1, VOA_DECOR_CAP_MAX=2, VOA_DECOR_CAP_MIN=4 };
enum { VOA_DECOR_NONE=0, VOA_DECOR_MOVE=1, VOA_DECOR_CLOSE=2, VOA_DECOR_MAX=3, VOA_DECOR_MIN=4, VOA_DECOR_MENU=5, VOA_DECOR_RESIZE=6 };
typedef struct {int client,maximized,fullscreen,border,title,w,h,scale,active,caps;VoaWLDecorRect window,part[VOA_DECOR_PARTS];} VoaWLDecorGeometry;
typedef struct {uint64_t reservations,stages,commits,releases,actions;int busy,reserved,lastAction,lastEdge,close;} VoaWLDecorStats;
VoaWLDecor *voa_decor_new(int fixture);
void voa_decor_close(VoaWLDecor*);
int voa_decor_bind(VoaWLDecor*,struct wl_compositor*,struct wl_subcompositor*,struct wl_shm*,struct wp_viewporter*,struct wl_surface*,struct xdg_toplevel*,const char*);
int voa_decor_geometry(int client,int max,int full,int w,int h,int scale,int active,int caps,VoaWLDecorGeometry*);
void voa_decor_content_size(int client,int max,int full,int *w,int *h);
int voa_decor_reserve(VoaWLDecor*,const VoaWLDecorGeometry*);
int voa_decor_stage(VoaWLDecor*);
void voa_decor_presented(VoaWLDecor*,int success);
int voa_decor_part(VoaWLDecor*,struct wl_surface*);
int voa_decor_hit(VoaWLDecor*,int part,double x,double y,int *edge);
int voa_decor_cursor(VoaWLDecor*,int part,double x,double y);
void voa_decor_press(VoaWLDecor*,struct wl_seat*,uint32_t serial,int part,double x,double y,uint32_t time,int right,int touch);
void voa_decor_release_press(VoaWLDecor*,int part,double x,double y,int touch);
void voa_decor_cancel(VoaWLDecor*,int touch);
int voa_decor_closing(VoaWLDecor*);
VoaWLDecorStats voa_decor_stats(VoaWLDecor*);
int voa_decor_fixture_release(VoaWLDecor*,int part,int slot);
int voa_decor_fixture_pixel(VoaWLDecor*,int part,int x,int y,uint32_t*);
#endif
