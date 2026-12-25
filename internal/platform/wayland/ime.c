//go:build linux && nativewayland

#define _GNU_SOURCE
#include "ime.h"
#include "text-input-unstable-v3-client-protocol.h"
#include <stdlib.h>
#include <string.h>

#define SURROUNDING_LIMIT 4000
#define BATCH_LIMIT 4096
#define HISTORY 64
typedef struct {
    uint64_t session,generation;
    int x,y,w,h,offered,cursor,anchor;
    size_t len;
    char text[SURROUNDING_LIMIT+1];
} Focus;
typedef struct {
    uint32_t serial;
    uint64_t generation;
    uint32_t before,after;
} History;
struct VoaWLIME {
    VoaWLInputState *owner;
    struct zwp_text_input_manager_v3 *manager;
    struct zwp_text_input_v3 *proxy;
    struct wl_seat *seat;
    struct wl_surface *surface;
    uint32_t managerName,serial;
    int fixture,entered,mismatch,inFlight;
    size_t queued;
    Focus desired,sent;
    History history[HISTORY];
    uint64_t eventSerial,enables,disables,commits,batches,rejected;
    char preedit[BATCH_LIMIT+1],commit[BATCH_LIMIT+1];
    size_t preeditLen,commitLen;
    int begin,end,invalid;
    uint32_t before,after;
};
static int min_i(int a,int b){return a<b?a:b;}
static int max_i(int a,int b){return a>b?a:b;}
static int ready(VoaWLIME*s){return s->fixture||s->proxy;}
static void reset_batch(VoaWLIME*s){
    s->preeditLen=s->commitLen=0;s->begin=s->end=s->invalid=0;s->before=s->after=0;
}
static void reset_history(VoaWLIME*s){memset(s->history,0,sizeof(s->history));}
static void commit_state(VoaWLIME*s,const Focus*f){
    if(s->proxy)zwp_text_input_v3_commit(s->proxy);
    s->commits++;s->serial++;
    History h={.serial=s->serial,.generation=f->generation};
    if(f->offered){h.before=(uint32_t)min_i(f->cursor,f->anchor);h.after=(uint32_t)(f->len-(size_t)max_i(f->cursor,f->anchor));}
    s->history[s->serial%HISTORY]=h;
}
static int deliver(VoaWLIME*s,uint64_t generation,int invalid){
    if(!generation)return 1;
    if(s->eventSerial==UINT64_MAX)return 0;
    VoaWLInput e={.kind=15,.ime_native=1,.ime_generation=generation,.ime_serial=++s->eventSerial,
        .ime_commit_size=(uint32_t)s->commitLen,.ime_delete_before=s->before,.ime_delete_after=s->after,
        .ime_cursor_begin=invalid?-2:s->begin,.ime_cursor_end=invalid?-2:s->end};
    char text[2*BATCH_LIMIT];
    memcpy(text,s->commit,s->commitLen);
    memcpy(text+s->commitLen,s->preedit,s->preeditLen);
    if(!voa_input_inject(s->owner,e,text,s->commitLen+s->preeditLen))return 0;
    s->batches++;s->queued++;return 1;
}
static void clear_projection(VoaWLIME*s){
    reset_batch(s);
    if(s->sent.generation)deliver(s,s->sent.generation,0);
}
static void disable(VoaWLIME*s){
    if(!s->sent.generation)return;
    if(s->proxy)zwp_text_input_v3_disable(s->proxy);
    s->disables++;reset_history(s);
    memset(&s->sent,0,sizeof(s->sent));
    commit_state(s,&s->sent);
    reset_batch(s);
    s->mismatch=0;
}
static int equal_focus(const Focus*a,const Focus*b){
    return a->session==b->session&&a->generation==b->generation&&a->x==b->x&&a->y==b->y&&a->w==b->w&&a->h==b->h&&
        a->offered==b->offered&&a->cursor==b->cursor&&a->anchor==b->anchor&&a->len==b->len&&
        (!a->len||memcmp(a->text,b->text,a->len)==0);
}
static void sync_focus(VoaWLIME*s){
    if(!ready(s)||!s->entered)return;
    Focus*f=&s->desired;
    int fresh=s->sent.generation!=f->generation||s->sent.session!=f->session||s->sent.offered!=f->offered;
    if(fresh){
        if(s->sent.generation==f->generation&&s->sent.offered!=f->offered)clear_projection(s);
        disable(s);
    }
    if(!f->generation)return;
    // An older done is still applied to the same editor, but pending
    // surrounding/rectangle updates await a matching protocol serial.
    if(!fresh&&(s->mismatch||s->queued||s->inFlight))return;
    if(!fresh&&equal_focus(&s->sent,f))return;
    if(fresh){
        if(s->proxy){
            zwp_text_input_v3_enable(s->proxy);
            zwp_text_input_v3_set_content_type(s->proxy,
                f->offered?ZWP_TEXT_INPUT_V3_CONTENT_HINT_NONE:ZWP_TEXT_INPUT_V3_CONTENT_HINT_SENSITIVE_DATA,
                ZWP_TEXT_INPUT_V3_CONTENT_PURPOSE_NORMAL);
        }
        s->enables++;
    }
    if(s->proxy){
        if(f->offered){
            if(fresh)zwp_text_input_v3_set_text_change_cause(s->proxy,ZWP_TEXT_INPUT_V3_CHANGE_CAUSE_OTHER);
            zwp_text_input_v3_set_surrounding_text(s->proxy,f->text,f->cursor,f->anchor);
        }
        zwp_text_input_v3_set_cursor_rectangle(s->proxy,f->x,f->y,f->w,f->h);
    }
    s->sent=*f;commit_state(s,&s->sent);
}
static void enter(VoaWLIME*s){
    if(s->entered)return;
    s->entered=1;s->mismatch=0;reset_history(s);reset_batch(s);memset(&s->sent,0,sizeof(s->sent));sync_focus(s);
}
static void leave(VoaWLIME*s){
    if(!s->entered)return;
    // The protocol itself disables state when focus moves. Do not issue
    // requests to a surface after leave. Clear its visual projection.
    clear_projection(s);s->entered=0;s->mismatch=0;reset_history(s);memset(&s->sent,0,sizeof(s->sent));
}
static void preedit(VoaWLIME*s,const char*t,int begin,int end){
    size_t n=t?strnlen(t,BATCH_LIMIT+1):0;
    if(n>BATCH_LIMIT){s->invalid=1;s->preeditLen=0;return;}
    s->preeditLen=n;if(n)memcpy(s->preedit,t,n);s->begin=begin;s->end=end;
}
static void committed(VoaWLIME*s,const char*t){
    size_t n=t?strnlen(t,BATCH_LIMIT+1):0;
    if(n>BATCH_LIMIT){s->invalid=1;s->commitLen=0;return;}
    s->commitLen=n;if(n)memcpy(s->commit,t,n);
}
static void deletion(VoaWLIME*s,uint32_t before,uint32_t after){s->before=before;s->after=after;}
static void done(VoaWLIME*s,uint32_t serial){
    History*h=&s->history[serial%HISTORY];
    if(s->entered&&s->sent.generation)s->mismatch=serial!=s->serial;
    if(!s->entered||!s->sent.generation||h->serial!=serial||h->generation!=s->sent.generation||s->desired.generation!=s->sent.generation){
        s->rejected++;reset_batch(s);return;
    }
    int invalid=s->invalid||s->before>h->before||s->after>h->after;
    if(invalid)s->rejected++;
    deliver(s,h->generation,invalid);
    reset_batch(s);
    // The next actor receipt/presented focus drives sync_focus. Never
    // publish surrounding text from before the just-delivered edit.
}
static void on_enter(void*d,struct zwp_text_input_v3*p,struct wl_surface*surface){(void)p;VoaWLIME*s=d;if(surface==s->surface)enter(s);}
static void on_leave(void*d,struct zwp_text_input_v3*p,struct wl_surface*surface){(void)p;VoaWLIME*s=d;if(surface==s->surface)leave(s);}
static void on_preedit(void*d,struct zwp_text_input_v3*p,const char*t,int32_t a,int32_t b){(void)p;preedit(d,t,a,b);}
static void on_commit(void*d,struct zwp_text_input_v3*p,const char*t){(void)p;committed(d,t);}
static void on_delete(void*d,struct zwp_text_input_v3*p,uint32_t a,uint32_t b){(void)p;deletion(d,a,b);}
static void on_done(void*d,struct zwp_text_input_v3*p,uint32_t serial){(void)p;done(d,serial);}
static const struct zwp_text_input_v3_listener listener={
    .enter=on_enter,.leave=on_leave,.preedit_string=on_preedit,.commit_string=on_commit,.delete_surrounding_text=on_delete,.done=on_done
};
static void bind_proxy(VoaWLIME*s){
    if(!s->proxy&&s->manager&&s->seat){
        s->proxy=zwp_text_input_manager_v3_get_text_input(s->manager,s->seat);
        if(s->proxy)zwp_text_input_v3_add_listener(s->proxy,&listener,s);
    }
}
static void destroy_proxy(VoaWLIME*s){
    leave(s);
    if(s->proxy)zwp_text_input_v3_destroy(s->proxy);
    s->proxy=NULL;s->serial=0;reset_history(s);
}
VoaWLIME *voa_ime_new(VoaWLInputState*owner){VoaWLIME*s=calloc(1,sizeof(*s));if(s)s->owner=owner;return s;}
void voa_ime_close(VoaWLIME*s){
    if(!s)return;
    // No pending delivery to a destroyed queue.
    s->entered=0;destroy_proxy(s);
    if(s->manager)zwp_text_input_manager_v3_destroy(s->manager);
    free(s);
}
int voa_ime_bind(VoaWLIME*s,struct wl_registry*r,uint32_t name){
    if(s->manager)return 1;
    s->manager=wl_registry_bind(r,name,&zwp_text_input_manager_v3_interface,1);
    if(!s->manager)return 0;
    s->managerName=name;bind_proxy(s);return 1;
}
void voa_ime_remove(VoaWLIME*s,uint32_t name){
    if(!s->manager||s->managerName!=name)return;
    destroy_proxy(s);zwp_text_input_manager_v3_destroy(s->manager);s->manager=NULL;s->managerName=0;
}
void voa_ime_seat(VoaWLIME*s,struct wl_seat*seat){
    if(s->seat!=seat){destroy_proxy(s);s->seat=seat;bind_proxy(s);}
}
void voa_ime_surface(VoaWLIME*s,struct wl_surface*surface){
    if(s->surface!=surface){leave(s);s->surface=surface;}
}
int voa_ime_focus(VoaWLIME*s,uint64_t session,uint64_t generation,int x,int y,int w,int h,const char*text,size_t n,int offered,int cursor,int anchor){
    if(generation&&(!session||w<=0||h<=0))return 0;
    if(offered&&(n>SURROUNDING_LIMIT||cursor<0||anchor<0||(size_t)cursor>n||(size_t)anchor>n||(n&&!text)))return 0;
    if(!offered){n=0;cursor=anchor=0;}
    Focus f={.session=session,.generation=generation,.x=x,.y=y,.w=w,.h=h,.offered=offered,.cursor=cursor,.anchor=anchor,.len=n};
    if(offered&&n)memcpy(f.text,text,n);
    if(!generation)memset(&f,0,sizeof(f));
    s->desired=f;sync_focus(s);return 1;
}
void voa_ime_popped(VoaWLIME*s){if(s->queued)s->queued--;s->inFlight=1;}
void voa_ime_ready(VoaWLIME*s){s->inFlight=0;sync_focus(s);}
void voa_ime_fixture(VoaWLIME*s,int op){
    s->fixture=1;
    if(op==1)enter(s);else if(op==2)leave(s);
}
void voa_ime_fixture_preedit(VoaWLIME*s,const char*t,int a,int b){preedit(s,t,a,b);}
void voa_ime_fixture_commit(VoaWLIME*s,const char*t){committed(s,t);}
void voa_ime_fixture_delete(VoaWLIME*s,uint32_t a,uint32_t b){deletion(s,a,b);}
void voa_ime_fixture_done(VoaWLIME*s,uint32_t serial){done(s,serial);}
VoaWLIMEStats voa_ime_stats(VoaWLIME*s){
    Focus*f=&s->sent;
    return (VoaWLIMEStats){s->serial,f->generation,s->enables,s->disables,s->commits,s->batches,s->rejected,
        s->entered,s->mismatch,f->offered,f->x,f->y,f->w,f->h,f->cursor,f->anchor};
}
