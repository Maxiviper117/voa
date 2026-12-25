#ifndef VOA_WINDOW_HOST_H
#define VOA_WINDOW_HOST_H
#include <stdint.h>
#include <stddef.h>
#include "cpu_surface.h"
typedef struct VoaHost VoaHost;
typedef struct {
    int kind, key, shift, repeat, ctrl, clipboard_ok;
 uint64_t clipboard_id,drop_id,drop_revision,drop_serial,drop_deadline;
 uint64_t ime_generation,ime_serial;
 uint32_t ime_commit_size,ime_delete_before,ime_delete_after;
 int ime_cursor_begin,ime_cursor_end,ime_commit_present,ime_caret_mode,ime_caret_delta;
    uint64_t ime_context_revision;
    int ime_range_flags,ime_replace_start,ime_replace_end,ime_mark_start,ime_mark_end,ime_selection_cursor,ime_selection_anchor,ime_visual_cursor,ime_visual_anchor;
 int drop_format,drop_uri_list;
 char *payload;
 size_t payload_size;
    uint64_t pointer_id;
    int pointer_type, primary;
    double x,y,wheel;
    char text[32];
} VoaHostInput;
typedef struct { uint64_t id,revision; int formats; double x,y,w,h; } VoaDropZone;
int voa_host_ime_focus(VoaHost*,uint64_t,uint64_t,int,int,int,int);
void voa_host_ime_ready(VoaHost*);
int voa_host_ime_fixture(VoaHost*,int,const char*,size_t);
int voa_host_drop_ack(VoaHost*,uint64_t,int);
int voa_host_drop_zones(VoaHost*,const VoaDropZone*,size_t);
int voa_host_drop_fixture(VoaHost*,double,double,int,int,const char*,size_t);
VoaHost *voa_host_open(const char *title,int w,int h);
VoaHost *voa_host_fixture(int w,int h);
void voa_host_close(VoaHost *h);
const char *voa_host_name(VoaHost *h);
VoaCPUSurface *voa_host_surface(VoaHost *h);
int voa_host_gpu_handles(VoaHost *h,uintptr_t *connection,uintptr_t *window);
int voa_host_metrics(VoaHost *h,int *w,int *height,double *scale);
int voa_host_refresh(VoaHost *h);
int voa_host_resize(VoaHost *h,int w,int height);
int voa_host_pump(VoaHost *h);
int voa_host_poll(VoaHost *h,int timeout,int latest,VoaHostInput *out);
int voa_host_changed(VoaHost *h,int consume);
int voa_host_closing(VoaHost *h);
int voa_host_suspended(VoaHost *h);
void voa_host_suspend_fixture(VoaHost *h,int suspended);
void voa_host_live(VoaHost *h,uintptr_t live);
void voa_host_arm(VoaHost *h,int armed);
int voa_host_expose(VoaHost *h);
int voa_host_wake(VoaHost *h);
int voa_host_inject(VoaHost *h,VoaHostInput input);
int voa_host_clipboard(VoaHost*,uint64_t,int,const char*,size_t);
int voa_host_inject_text(VoaHost*,VoaHostInput,const char*,size_t);
int voa_host_cursor(VoaHost *h,int shape);
int voa_host_cursor_shape(VoaHost *h);
int voa_host_pointer_fixture(VoaHost *h,int kind,int type,uint64_t id,double x,double y);
int voa_host_utf16_fixture(VoaHost *h,uint16_t unit);
int voa_host_key_reset_fixture(VoaHost *h);
#ifndef _WIN32
uint32_t voa_host_ime_style_fixture(const uint8_t*,size_t);
int voa_host_key_fixture(VoaHost *h,const char *layout,const char *variant,const char *options);
int voa_host_key_named(VoaHost *h,const char *name,unsigned state,int down,uint32_t time);
#endif
#endif
