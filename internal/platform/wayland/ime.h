#ifndef VOA_WAYLAND_IME_H
#define VOA_WAYLAND_IME_H
#include "input.h"
typedef struct VoaWLIME VoaWLIME;
typedef struct {
    uint32_t serial;
    uint64_t generation, enables, disables, commits, batches, rejected;
    int entered, mismatch, offered, x,y,w,h,cursor,anchor;
} VoaWLIMEStats;
VoaWLIME *voa_ime_new(VoaWLInputState*);
void voa_ime_close(VoaWLIME*);
int voa_ime_bind(VoaWLIME*,struct wl_registry*,uint32_t);
void voa_ime_remove(VoaWLIME*,uint32_t);
void voa_ime_seat(VoaWLIME*,struct wl_seat*);
void voa_ime_surface(VoaWLIME*,struct wl_surface*);
int voa_ime_focus(VoaWLIME*,uint64_t,uint64_t,int,int,int,int,const char*,size_t,int,int,int);
void voa_ime_popped(VoaWLIME*);
void voa_ime_ready(VoaWLIME*);
void voa_ime_fixture(VoaWLIME*,int);
void voa_ime_fixture_preedit(VoaWLIME*,const char*,int,int);
void voa_ime_fixture_commit(VoaWLIME*,const char*);
void voa_ime_fixture_delete(VoaWLIME*,uint32_t,uint32_t);
void voa_ime_fixture_done(VoaWLIME*,uint32_t);
VoaWLIMEStats voa_ime_stats(VoaWLIME*);
#endif
