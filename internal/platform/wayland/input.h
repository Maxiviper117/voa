#ifndef VOA_WAYLAND_INPUT_H
#define VOA_WAYLAND_INPUT_H
#include <stdint.h>
#include <stddef.h>
#include <poll.h>
#include <wayland-client.h>
typedef struct VoaWLInputState VoaWLInputState;
typedef struct {
    int kind,key,shift,repeat,ctrl,clipboard_ok;
    uint64_t pointer_id,clipboard_id,ime_generation,ime_serial,drop_id,drop_revision,drop_serial,drop_deadline;
    int drop_format,drop_uri_list;
    uint32_t ime_commit_size,ime_delete_before,ime_delete_after;
    int ime_cursor_begin,ime_cursor_end,ime_native,ime_commit_present,ime_caret_mode,ime_caret_delta;
    uint64_t ime_context_revision;
    int ime_range_flags,ime_replace_start,ime_replace_end,ime_mark_start,ime_mark_end,ime_selection_cursor,ime_selection_anchor,ime_visual_cursor,ime_visual_anchor;
    int pointer_type,primary;
    double x,y,wheel;
    char text[32];
    char *payload;
    size_t payload_size;
} VoaWLInput;
typedef struct {uint64_t id,revision;int formats;double x,y,w,h;} VoaWLDropZone;
typedef struct VoaWLIME VoaWLIME;
typedef struct VoaWLDecor VoaWLDecor;
void voa_input_decor(VoaWLInputState*,VoaWLDecor*);
void voa_input_cancel_decor(VoaWLInputState*);
VoaWLIME *voa_input_ime(VoaWLInputState*);
VoaWLInputState *voa_input_new(void);
void voa_input_close(VoaWLInputState*);
int voa_input_bind(VoaWLInputState*,struct wl_registry*,uint32_t,uint32_t);
void voa_input_remove(VoaWLInputState*,uint32_t);
void voa_input_surface(VoaWLInputState*,struct wl_surface*,struct wl_compositor*,struct wl_shm*,int);
int voa_input_failed(VoaWLInputState*);
int voa_input_pending(VoaWLInputState*);
int voa_input_timeout(VoaWLInputState*,int,int64_t);
void voa_input_tick(VoaWLInputState*,int64_t);
int voa_input_next(VoaWLInputState*,int,VoaWLInput*);
int voa_input_inject(VoaWLInputState*,VoaWLInput,const char*,size_t);
int voa_input_cursor(VoaWLInputState*,int);
void voa_input_drop_suspend(VoaWLInputState*,int);
int voa_input_drop_zones(VoaWLInputState*,const VoaWLDropZone*,size_t);
int voa_input_drop_ack(VoaWLInputState*,uint64_t,int);
int voa_input_fixture_drop_enter(VoaWLInputState*,int,int,double,double);
int voa_input_fixture_drop_begin(VoaWLInputState*,int64_t);
void voa_input_fixture_drop_leave(VoaWLInputState*);
uint64_t voa_input_fixture_drop_finished(VoaWLInputState*);
void voa_input_data_manager(VoaWLInputState*,struct wl_data_device_manager*);
int voa_input_data_fds(VoaWLInputState*,struct pollfd*,int);
int voa_input_clipboard(VoaWLInputState*,uint64_t,int,const char*,size_t,int64_t);
void voa_input_fixture_data_enable(VoaWLInputState*);
void voa_input_fixture_data_focus(VoaWLInputState*,int);
void voa_input_fixture_data_serial(VoaWLInputState*,uint32_t,int64_t);
int voa_input_fixture_data_confirm(VoaWLInputState*,int);
int voa_input_fixture_data_read(VoaWLInputState*,uint64_t,int64_t);
int voa_input_fixture_data_send(VoaWLInputState*,int64_t);
int voa_input_fixture_layout(VoaWLInputState*,const char*,const char*);
int voa_input_fixture_mods(VoaWLInputState*,int,int,int,int);
int voa_input_fixture_key(VoaWLInputState*,const char*,int,int64_t);
int voa_input_fixture_pointer(VoaWLInputState*,int,int,uint64_t,double,double);
void voa_input_fixture_repeat(VoaWLInputState*,int,int);
void voa_input_fixture_touch_cancel(VoaWLInputState*);
int voa_input_fixture_wheel(VoaWLInputState*,double,double,double,int32_t,int32_t);
#endif
