#ifndef VOA_WAYLAND_DATA_H
#define VOA_WAYLAND_DATA_H
#include "input.h"
#include <poll.h>
typedef struct VoaWLData VoaWLData;
VoaWLData *voa_data_new(VoaWLInputState*);
void voa_data_close(VoaWLData*);
void voa_data_bind(VoaWLData*,struct wl_data_device_manager*,struct wl_seat*);
void voa_data_focus(VoaWLData*,int);
void voa_data_serial(VoaWLData*,uint32_t,int64_t);
int voa_data_request(VoaWLData*,uint64_t,int,const char*,size_t,int64_t);
int voa_data_fds(VoaWLData*,struct pollfd*,int);
int voa_data_timeout(VoaWLData*,int,int64_t);
void voa_data_progress(VoaWLData*,int64_t);
void voa_data_fixture(VoaWLData*);
int voa_data_fixture_confirm(VoaWLData*,int);
int voa_data_fixture_read(VoaWLData*,uint64_t,int64_t);
int voa_data_fixture_send(VoaWLData*,int64_t);
void voa_data_surface(VoaWLData*,struct wl_surface*);
void voa_data_suspend(VoaWLData*,int);
int voa_data_drop_zones(VoaWLData*,const VoaWLDropZone*,size_t);
int voa_data_drop_remaining(VoaWLData*,uint64_t,int64_t);
int voa_data_drop_ack(VoaWLData*,uint64_t,int,int64_t);
int voa_data_fixture_drop_enter(VoaWLData*,int,int,double,double);
int voa_data_fixture_drop_begin(VoaWLData*,int64_t);
void voa_data_fixture_drop_leave(VoaWLData*);
uint64_t voa_data_fixture_drop_finished(VoaWLData*);
#endif
