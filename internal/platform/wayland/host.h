#ifndef VOA_WAYLAND_HOST_H
#define VOA_WAYLAND_HOST_H
#include <stdint.h>
#include "input.h"
#include "ime.h"
typedef struct VoaWL VoaWL;
typedef struct {int x,y,w,h;} VoaWLRect;
typedef struct {int lw,lh,pw,ph,scale120,refresh,suspended,configured;} VoaWLMetrics;
typedef struct {uint64_t commits,releases,copied,gpuStages;int busy,last;} VoaWLStats;
enum { VOA_WL_ERROR=-1, VOA_WL_BUSY=0, VOA_WL_COMMITTED=1 };
VoaWL *voa_wl_open(const char*,int,int);
VoaWL *voa_wl_fixture(int,int);
void voa_wl_close(VoaWL*);
VoaWLStats voa_wl_stats(VoaWL*);
int voa_wl_metrics(VoaWL*,VoaWLMetrics*);
int voa_wl_gpu_handles(VoaWL*,uintptr_t*,uintptr_t*);
int voa_wl_gpu_prepare(VoaWL*,int,int);
int voa_wl_pump(VoaWL*,int);
int voa_wl_wake(VoaWL*);
int voa_wl_take_wake(VoaWL*);
int voa_wl_changed(VoaWL*,int);
int voa_wl_closing(VoaWL*);
int voa_wl_expose(VoaWL*);
int voa_wl_resize(VoaWL*,int,int);
int voa_wl_submit(VoaWL*,const uint32_t*,int,int,const VoaWLRect*,int,int*);
int voa_wl_read(VoaWL*,uint32_t*,int,int);
int voa_wl_fixture_configure(VoaWL*,uint32_t,int,int,int);
int voa_wl_fixture_scale(VoaWL*,int);
int voa_wl_fixture_release(VoaWL*,int);
int voa_wl_input_next(VoaWL*,int,VoaWLInput*);
int voa_wl_ime_focus(VoaWL*,uint64_t,uint64_t,int,int,int,int,const char*,size_t,int,int,int);
void voa_wl_ime_ready(VoaWL*);
void voa_wl_fixture_ime(VoaWL*,int);
void voa_wl_fixture_ime_preedit(VoaWL*,const char*,int,int);
void voa_wl_fixture_ime_commit(VoaWL*,const char*);
void voa_wl_fixture_ime_delete(VoaWL*,uint32_t,uint32_t);
void voa_wl_fixture_ime_done(VoaWL*,uint32_t);
VoaWLIMEStats voa_wl_ime_stats(VoaWL*);
int voa_wl_input_inject(VoaWL*,VoaWLInput,const char*,size_t);
int voa_wl_cursor(VoaWL*,int);
int voa_wl_drop_zones(VoaWL*,const VoaWLDropZone*,size_t);
int voa_wl_drop_ack(VoaWL*,uint64_t,int);
int voa_wl_fixture_drop_enter(VoaWL*,int,int,double,double);
int voa_wl_fixture_drop_begin(VoaWL*,int64_t);
void voa_wl_fixture_drop_leave(VoaWL*);
uint64_t voa_wl_fixture_drop_finished(VoaWL*);
int voa_wl_clipboard(VoaWL*,uint64_t,int,const char*,size_t);
void voa_wl_fixture_data_enable(VoaWL*);
void voa_wl_fixture_data_focus(VoaWL*,int);
void voa_wl_fixture_data_serial(VoaWL*,uint32_t,int64_t);
int voa_wl_fixture_data_request(VoaWL*,uint64_t,int,const char*,size_t,int64_t);
int voa_wl_fixture_data_confirm(VoaWL*,int);
int voa_wl_fixture_data_read(VoaWL*,uint64_t,int64_t);
int voa_wl_fixture_data_send(VoaWL*,int64_t);
int voa_wl_fixture_layout(VoaWL*,const char*,const char*);
int voa_wl_fixture_mods(VoaWL*,int,int,int,int);
int voa_wl_fixture_key(VoaWL*,const char*,int,int64_t);
int voa_wl_fixture_input_pointer(VoaWL*,int,int,uint64_t,double,double);
void voa_wl_fixture_repeat(VoaWL*,int,int);
void voa_wl_fixture_tick(VoaWL*,int64_t);
void voa_wl_fixture_touch_cancel(VoaWL*);
int voa_wl_fixture_wheel(VoaWL*,double,double,double,int32_t,int32_t);
int voa_wl_fixture_read_slot(VoaWL*,int,uint32_t*,int,int);
int voa_wl_fixture_last_slot(VoaWL*);
int voa_wl_fixture_busy(VoaWL*);
uint32_t voa_wl_fixture_acked(VoaWL*);
#endif
