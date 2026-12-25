//go:build linux && nativewayland

#define _GNU_SOURCE
#include "input.h"
#include "data.h"
#include "ime.h"
#include "decor.h"
#include <wayland-cursor.h>
#include <xkbcommon/xkbcommon.h>
#include <xkbcommon/xkbcommon-compose.h>
#include <xkbcommon/xkbcommon-keysyms.h>
#include <linux/input-event-codes.h>
#include <limits.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

#define LIMIT 65536
#define TEXT_LIMIT (1u<<20)
typedef struct {uint64_t id;int type,primary;double x,y;} Contact;
struct VoaWLInputState {
    struct wl_seat *seat;
    struct wl_data_device_manager *dataManager;
    VoaWLData *data;
    VoaWLIME *ime;
    VoaWLDecor *decor;
    struct wl_surface *decorSurface;
    int decorPart,decorCursor,decorTouchActive,decorTouchPart;
    int32_t decorTouchID;
    double decorTouchX,decorTouchY;
    struct wl_pointer *pointer;
    struct wl_keyboard *keyboard;
    struct wl_touch *touch;
    struct wl_surface *surface,*cursorSurface;
    struct wl_compositor *compositor;
    struct wl_shm *shm;
    struct wl_cursor_theme *theme;
    uint32_t seatName,enterSerial;
    int cursor,scale120,cursorScale,pointerFocused,keyFocused,failed;
    double x,y,axis;
    int64_t discrete,value120;
    int hasDiscrete,has120;
    struct xkb_context *context;
    struct xkb_keymap *map;
    struct xkb_state *state;
    struct xkb_compose_state *compose;
    int repeatRate,repeatDelay;
    int64_t repeatNext;
    xkb_keycode_t repeatKey;
    Contact contacts[64];
    size_t contactCount;
    int primaryOwned;
    VoaWLInput *queue;
    size_t head,count,capacity;
};
static int min_i(int a,int b){return a<b?a:b;}
static int max_i(int a,int b){return a>b?a:b;}
static int64_t now_ms(void){struct timespec t;clock_gettime(CLOCK_MONOTONIC,&t);return (int64_t)t.tv_sec*1000+t.tv_nsec/1000000;}
static void reset_repeat(VoaWLInputState *s){s->repeatKey=0;s->repeatNext=0;}
static int enqueue(VoaWLInputState *s,VoaWLInput e,const char *text,size_t len){
    if(s->failed)return 0;
    e.payload=NULL;e.payload_size=0;
    memset(e.text,0,sizeof(e.text));
    if(len>TEXT_LIMIT){s->failed=1;return 0;}
    if(len){
        e.payload_size=len;
        if(!text){s->failed=1;return 0;}
        if(len<sizeof(e.text))memcpy(e.text,text,len);
        else{e.payload=malloc(len+1);if(!e.payload){s->failed=1;return 0;}memcpy(e.payload,text,len);e.payload[len]=0;e.payload_size=len;}
    }
    if(s->count==s->capacity){
        size_t n=s->capacity?s->capacity*2:256;
        if(n>LIMIT){free(e.payload);s->failed=1;return 0;}
        VoaWLInput*q=calloc(n,sizeof(*q));if(!q){free(e.payload);s->failed=1;return 0;}
        for(size_t i=0;i<s->count;i++)q[i]=s->queue[(s->head+i)%s->capacity];
        free(s->queue);s->queue=q;s->capacity=n;s->head=0;
    }
    s->queue[(s->head+s->count)%s->capacity]=e;s->count++;return 1;
}
int voa_input_inject(VoaWLInputState*s,VoaWLInput e,const char*text,size_t len){return enqueue(s,e,text,len);}
int voa_input_next(VoaWLInputState*s,int latest,VoaWLInput*out){
    if(!s->count)return 0;
    *out=s->queue[s->head];s->head=(s->head+1)%s->capacity;s->count--;
    if(latest&&out->kind==6)while(s->count){
        VoaWLInput *n=&s->queue[s->head];
        if(n->kind!=6||n->pointer_id!=out->pointer_id||n->pointer_type!=out->pointer_type)break;
        free(out->payload);*out=*n;s->head=(s->head+1)%s->capacity;s->count--;
    }
    if(out->kind==13){
        int remaining=voa_data_drop_remaining(s->data,out->drop_serial,now_ms());
        if(remaining<=0){free(out->payload);*out=(VoaWLInput){.kind=3};}
        else out->drop_deadline=(uint64_t)remaining;
    }
    if(out->kind==15&&out->ime_native)voa_ime_popped(s->ime);
    return out->kind;
}
int voa_input_pending(VoaWLInputState*s){return s&&s->count>0;}
int voa_input_failed(VoaWLInputState*s){return !s||s->failed;}
static Contact *find(VoaWLInputState*s,int type,uint64_t id){
    for(size_t i=0;i<s->contactCount;i++)if(s->contacts[i].type==type&&s->contacts[i].id==id)return &s->contacts[i];
    return NULL;
}
static void pointer_event(VoaWLInputState*s,int kind,int type,uint64_t id,double x,double y){
    Contact*c=find(s,type,id);
    if(kind==7){
        if(c)return;
        if(s->contactCount==64){s->failed=1;return;}
        c=&s->contacts[s->contactCount++];*c=(Contact){id,type,!s->primaryOwned,x,y};
        if(c->primary)s->primaryOwned=1;
    }else if(!c&&(kind!=6||type!=1))return;
    VoaWLInput e={.kind=kind,.pointer_type=type,.pointer_id=id,.primary=c?c->primary:!s->primaryOwned,.x=x,.y=y};
    if(c){c->x=x;c->y=y;}
    if(kind==2||kind==11){
        if(c->primary)s->primaryOwned=0;
        size_t i=(size_t)(c-s->contacts);s->contacts[i]=s->contacts[--s->contactCount];
    }
    enqueue(s,e,NULL,0);
}
static void cancel_type(VoaWLInputState*s,int type){
    for(size_t i=0;i<s->contactCount;){
        Contact c=s->contacts[i];
        if(!type||c.type==type)pointer_event(s,11,c.type,c.id,c.x,c.y);else i++;
    }
}
static void focus_lost(VoaWLInputState*s){
    reset_repeat(s);if(s->compose)xkb_compose_state_reset(s->compose);
    voa_data_focus(s->data,0);
    voa_decor_cancel(s->decor,0);voa_decor_cancel(s->decor,1);s->decorTouchActive=0;
    cancel_type(s,0);enqueue(s,(VoaWLInput){.kind=8},NULL,0);
}
static void axis_frame(VoaWLInputState*s){
    double d=s->has120?s->value120*48.0/120.0:s->hasDiscrete?s->discrete*48.0:s->axis;
    if(d)enqueue(s,(VoaWLInput){.kind=10,.x=s->x,.y=s->y,.wheel=d},NULL,0);
    s->axis=0;s->discrete=0;s->value120=0;s->hasDiscrete=s->has120=0;
}
static void cursor_drop(VoaWLInputState*s){
    if(s->cursorSurface)wl_surface_destroy(s->cursorSurface);
    if(s->theme)wl_cursor_theme_destroy(s->theme);
    s->cursorSurface=NULL;s->theme=NULL;s->cursorScale=0;
}
static int cursor_apply(VoaWLInputState*s,int shape){
    static const char *names[]={"left_ptr","text","wait","crosshair","progress","nwse-resize","nesw-resize","ew-resize","ns-resize","move","not-allowed","pointer"};
    if(shape<0||shape>=(int)(sizeof(names)/sizeof(*names)))return 0;
    if((!s->pointerFocused&&!s->decorSurface)||!s->pointer||!s->surface)return 1;
    if(!s->shm||!s->compositor)return 0;
    int scale=max_i(1,(s->scale120+119)/120);
    if(!s->theme||s->cursorScale!=scale){
        cursor_drop(s);
        s->theme=wl_cursor_theme_load(NULL,24*scale,s->shm);
        s->cursorSurface=wl_compositor_create_surface(s->compositor);
        if(!s->theme||!s->cursorSurface){cursor_drop(s);return 0;}
        s->cursorScale=scale;
    }
    struct wl_cursor*c=wl_cursor_theme_get_cursor(s->theme,names[shape]);
    if(!c)c=wl_cursor_theme_get_cursor(s->theme,"left_ptr");
    if(!c||!c->image_count)return 0;
    struct wl_cursor_image*i=c->images[0];struct wl_buffer*b=wl_cursor_image_get_buffer(i);
    if(!b)return 0;
    wl_pointer_set_cursor(s->pointer,s->enterSerial,s->cursorSurface,i->hotspot_x/scale,i->hotspot_y/scale);
    wl_surface_set_buffer_scale(s->cursorSurface,scale);
    wl_surface_attach(s->cursorSurface,b,0,0);
    wl_surface_damage_buffer(s->cursorSurface,0,0,i->width,i->height);
    wl_surface_commit(s->cursorSurface);return 1;
}
int voa_input_cursor(VoaWLInputState*s,int shape){
    if(shape<0||shape>11)return 0;
    s->cursor=shape;
    return s->decorSurface?1:cursor_apply(s,shape);
}
void voa_input_decor(VoaWLInputState*s,VoaWLDecor*d){s->decor=d;}
void voa_input_cancel_decor(VoaWLInputState*s){
    if(s->decorSurface){s->decorSurface=NULL;s->enterSerial=0;}
    s->decorTouchActive=0;voa_decor_cancel(s->decor,0);voa_decor_cancel(s->decor,1);
}
void voa_input_surface(VoaWLInputState*s,struct wl_surface*surface,struct wl_compositor*c,struct wl_shm*shm,int scale){
    voa_ime_surface(s->ime,surface);
    s->surface=surface;s->compositor=c;s->shm=shm;voa_data_surface(s->data,surface);
    if(s->scale120!=scale){s->scale120=scale;if(s->decorSurface)cursor_apply(s,s->decorCursor);else if(s->pointerFocused)voa_input_cursor(s,s->cursor);}
}
static void p_enter(void*d,struct wl_pointer*p,uint32_t serial,struct wl_surface*surface,wl_fixed_t x,wl_fixed_t y){
    (void)p;VoaWLInputState*s=d;int part=voa_decor_part(s->decor,surface);
    if(surface!=s->surface&&part<0)return;
    s->enterSerial=serial;s->x=wl_fixed_to_double(x);s->y=wl_fixed_to_double(y);
    voa_decor_cancel(s->decor,0);
    if(part>=0){
        if(s->pointerFocused)cancel_type(s,1);
        s->pointerFocused=0;s->decorSurface=surface;s->decorPart=part;
        s->decorCursor=voa_decor_cursor(s->decor,part,s->x,s->y);cursor_apply(s,s->decorCursor);return;
    }
    s->decorSurface=NULL;s->pointerFocused=1;
    voa_input_cursor(s,s->cursor);pointer_event(s,6,1,1,s->x,s->y);
}
static void p_leave(void*d,struct wl_pointer*p,uint32_t serial,struct wl_surface*surface){
    (void)p;(void)serial;VoaWLInputState*s=d;
    if(surface==s->decorSurface){voa_decor_cancel(s->decor,0);s->decorSurface=NULL;s->enterSerial=0;return;}
    if(surface!=s->surface)return;
    cancel_type(s,1);s->pointerFocused=0;s->enterSerial=0;axis_frame(s);
}
static void p_motion(void*d,struct wl_pointer*p,uint32_t time,wl_fixed_t x,wl_fixed_t y){
    (void)p;(void)time;VoaWLInputState*s=d;
    if(s->decorSurface){
        s->x=wl_fixed_to_double(x);s->y=wl_fixed_to_double(y);
        int shape=voa_decor_cursor(s->decor,s->decorPart,s->x,s->y);
        if(shape!=s->decorCursor){s->decorCursor=shape;cursor_apply(s,shape);}return;
    }
    if(!s->pointerFocused)return;
    s->x=wl_fixed_to_double(x);s->y=wl_fixed_to_double(y);pointer_event(s,6,1,1,s->x,s->y);
}
static void p_button(void*d,struct wl_pointer*p,uint32_t serial,uint32_t time,uint32_t button,uint32_t state){
    (void)p;VoaWLInputState*s=d;
    if(s->decorSurface){
        if(button==BTN_LEFT||button==BTN_RIGHT){
            if(state==WL_POINTER_BUTTON_STATE_PRESSED)voa_decor_press(s->decor,s->seat,serial,s->decorPart,s->x,s->y,time,button==BTN_RIGHT,0);
            else if(button==BTN_LEFT)voa_decor_release_press(s->decor,s->decorPart,s->x,s->y,0);
        }
        return;
    }
    if(!s->pointerFocused||button!=BTN_LEFT)return;
    if(state==WL_POINTER_BUTTON_STATE_PRESSED)voa_data_serial(s->data,serial,now_ms());
    pointer_event(s,state==WL_POINTER_BUTTON_STATE_PRESSED?7:2,1,1,s->x,s->y);
}
static void p_axis(void*d,struct wl_pointer*p,uint32_t time,uint32_t axis,wl_fixed_t value){
    (void)time;VoaWLInputState*s=d;if(axis!=WL_POINTER_AXIS_VERTICAL_SCROLL||!s->pointerFocused)return;
    s->axis+=wl_fixed_to_double(value);
    if(wl_pointer_get_version(p)<WL_POINTER_FRAME_SINCE_VERSION)axis_frame(s);
}
static void p_frame(void*d,struct wl_pointer*p){(void)p;axis_frame(d);}
static void p_source(void*d,struct wl_pointer*p,uint32_t source){(void)d;(void)p;(void)source;}
static void p_stop(void*d,struct wl_pointer*p,uint32_t time,uint32_t axis){(void)d;(void)p;(void)time;(void)axis;}
static void p_discrete(void*d,struct wl_pointer*p,uint32_t axis,int32_t discrete){
    (void)p;VoaWLInputState*s=d;if(axis==WL_POINTER_AXIS_VERTICAL_SCROLL&&s->pointerFocused){s->discrete+=discrete;s->hasDiscrete=1;}
}
static void p_value120(void*d,struct wl_pointer*p,uint32_t axis,int32_t value){
    (void)p;VoaWLInputState*s=d;if(axis==WL_POINTER_AXIS_VERTICAL_SCROLL&&s->pointerFocused){s->value120+=value;s->has120=1;}
}
static const struct wl_pointer_listener pointer_listener={.enter=p_enter,.leave=p_leave,.motion=p_motion,.button=p_button,.axis=p_axis,.frame=p_frame,.axis_source=p_source,.axis_stop=p_stop,.axis_discrete=p_discrete,.axis_value120=p_value120};
static uint64_t touch_id(int32_t id){return (uint64_t)(uint32_t)id+1;}
static void t_down(void*d,struct wl_touch*t,uint32_t serial,uint32_t time,struct wl_surface*surface,int32_t id,wl_fixed_t x,wl_fixed_t y){
    (void)t;VoaWLInputState*s=d;
    if(surface==s->surface){voa_data_serial(s->data,serial,now_ms());pointer_event(s,7,2,touch_id(id),wl_fixed_to_double(x),wl_fixed_to_double(y));return;}
    int part=voa_decor_part(s->decor,surface);
    if(part<0||s->decorTouchActive)return;
    s->decorTouchActive=1;s->decorTouchID=id;s->decorTouchPart=part;s->decorTouchX=wl_fixed_to_double(x);s->decorTouchY=wl_fixed_to_double(y);
    voa_decor_press(s->decor,s->seat,serial,part,s->decorTouchX,s->decorTouchY,time,0,1);
}
static void t_up(void*d,struct wl_touch*t,uint32_t serial,uint32_t time,int32_t id){
    (void)t;(void)serial;(void)time;VoaWLInputState*s=d;
    if(s->decorTouchActive&&s->decorTouchID==id){
        voa_decor_release_press(s->decor,s->decorTouchPart,s->decorTouchX,s->decorTouchY,1);s->decorTouchActive=0;return;
    }
    Contact*c=find(s,2,touch_id(id));if(c)pointer_event(s,2,2,c->id,c->x,c->y);
}
static void t_motion(void*d,struct wl_touch*t,uint32_t time,int32_t id,wl_fixed_t x,wl_fixed_t y){
    (void)t;(void)time;VoaWLInputState*s=d;
    if(s->decorTouchActive&&s->decorTouchID==id){s->decorTouchX=wl_fixed_to_double(x);s->decorTouchY=wl_fixed_to_double(y);return;}
    pointer_event(s,6,2,touch_id(id),wl_fixed_to_double(x),wl_fixed_to_double(y));
}
static void t_frame(void*d,struct wl_touch*t){(void)d;(void)t;}
static void t_cancel(void*d,struct wl_touch*t){(void)t;VoaWLInputState*s=d;voa_decor_cancel(s->decor,1);s->decorTouchActive=0;cancel_type(s,2);}
static void t_shape(void*d,struct wl_touch*t,int32_t id,wl_fixed_t major,wl_fixed_t minor){(void)d;(void)t;(void)id;(void)major;(void)minor;}
static void t_orientation(void*d,struct wl_touch*t,int32_t id,wl_fixed_t orientation){(void)d;(void)t;(void)id;(void)orientation;}
static const struct wl_touch_listener touch_listener={.down=t_down,.up=t_up,.motion=t_motion,.frame=t_frame,.cancel=t_cancel,.shape=t_shape,.orientation=t_orientation};

static int logical_key(xkb_keysym_t k){
    const int scan=1<<30;
    if(k>=XKB_KEY_F1&&k<=XKB_KEY_F12)return scan+58+(int)(k-XKB_KEY_F1);
    if(k>=XKB_KEY_F13&&k<=XKB_KEY_F24)return scan+104+(int)(k-XKB_KEY_F13);
    if(k>=XKB_KEY_KP_1&&k<=XKB_KEY_KP_9)return scan+89+(int)(k-XKB_KEY_KP_1);
    switch(k){
    case XKB_KEY_Left:case XKB_KEY_KP_Left:return scan+80;case XKB_KEY_Right:case XKB_KEY_KP_Right:return scan+79;
    case XKB_KEY_Up:case XKB_KEY_KP_Up:return scan+82;case XKB_KEY_Down:case XKB_KEY_KP_Down:return scan+81;
    case XKB_KEY_Home:case XKB_KEY_KP_Home:return scan+74;case XKB_KEY_End:case XKB_KEY_KP_End:return scan+77;
    case XKB_KEY_Page_Up:case XKB_KEY_KP_Page_Up:return scan+75;case XKB_KEY_Page_Down:case XKB_KEY_KP_Page_Down:return scan+78;
    case XKB_KEY_Insert:case XKB_KEY_KP_Insert:return scan+73;case XKB_KEY_Delete:case XKB_KEY_KP_Delete:return 127;
    case XKB_KEY_BackSpace:return 8;case XKB_KEY_Tab:case XKB_KEY_ISO_Left_Tab:return 9;
    case XKB_KEY_Return:case XKB_KEY_KP_Enter:return 13;case XKB_KEY_Escape:return 27;
    case XKB_KEY_Caps_Lock:return scan+57;case XKB_KEY_Num_Lock:return scan+83;case XKB_KEY_Scroll_Lock:return scan+71;
    case XKB_KEY_Print:return scan+70;case XKB_KEY_Pause:return scan+72;
    case XKB_KEY_KP_0:return scan+98;case XKB_KEY_KP_Decimal:return scan+99;
    case XKB_KEY_KP_Divide:return scan+84;case XKB_KEY_KP_Multiply:return scan+85;case XKB_KEY_KP_Subtract:return scan+86;case XKB_KEY_KP_Add:return scan+87;
    default:{uint32_t ch=xkb_keysym_to_utf32(xkb_keysym_to_lower(k));return ch>=32&&ch!=127?(int)ch:0;}
    }
}
static int shortcut(VoaWLInputState*s,xkb_keycode_t code,const char*name){
    xkb_mod_index_t m=xkb_keymap_mod_get_index(s->map,name);
    return m!=XKB_MOD_INVALID&&xkb_state_mod_index_is_active(s->state,m,XKB_STATE_MODS_EFFECTIVE)>0&&xkb_state_mod_index_is_consumed(s->state,code,m)==0;
}
static void key_event(VoaWLInputState*s,int key,int shift,int repeat,int ctrl){
    if(key)enqueue(s,(VoaWLInput){.kind=5,.key=key,.shift=shift,.repeat=repeat,.ctrl=ctrl},NULL,0);
}
static void commit(VoaWLInputState*s,xkb_keycode_t code,int composed){
    int n=composed?xkb_compose_state_get_utf8(s->compose,NULL,0):xkb_state_key_get_utf8(s->state,code,NULL,0);
    if(n<=0)return;
    if((size_t)n>TEXT_LIMIT){s->failed=1;return;}
    char inlineText[32];char*buf=n<(int)sizeof(inlineText)?inlineText:malloc((size_t)n+1);
    if(!buf){s->failed=1;return;}
    int count=composed?xkb_compose_state_get_utf8(s->compose,buf,(size_t)n+1):xkb_state_key_get_utf8(s->state,code,buf,(size_t)n+1);
    if(count==n&&(unsigned char)buf[0]>=32&&(unsigned char)buf[0]!=127)enqueue(s,(VoaWLInput){.kind=4},buf,(size_t)n);
    if(buf!=inlineText)free(buf);
}
static int translate(VoaWLInputState*s,xkb_keycode_t code,int repeat){
    if(!s->state||!s->compose)return 0;
    xkb_keysym_t sym=xkb_state_key_get_one_sym(s->state,code);
    int key=logical_key(sym);
    if(key>=32&&key!=127&&key<(1<<30)){
        const xkb_keysym_t *base=NULL;xkb_layout_index_t group=xkb_state_key_get_layout(s->state,code);
        if(group!=XKB_LAYOUT_INVALID&&xkb_keymap_key_get_syms_by_level(s->map,code,group,0,&base)==1){
            int k=logical_key(base[0]);if(k>=32&&k!=127&&k<(1<<30))key=k;
        }
    }
    int shift=xkb_state_mod_name_is_active(s->state,XKB_MOD_NAME_SHIFT,XKB_STATE_MODS_EFFECTIVE)>0;
    int ctrl=shortcut(s,code,XKB_MOD_NAME_CTRL),alt=shortcut(s,code,"Mod1"),super=shortcut(s,code,"Mod4");
    if(ctrl||alt||super){xkb_compose_state_reset(s->compose);key_event(s,key,shift,repeat,ctrl&&!alt&&!super);return 1;}
    xkb_compose_state_feed(s->compose,sym);
    switch(xkb_compose_state_get_status(s->compose)){
    case XKB_COMPOSE_COMPOSING:return 0;
    case XKB_COMPOSE_COMPOSED:commit(s,code,1);xkb_compose_state_reset(s->compose);return 0;
    case XKB_COMPOSE_CANCELLED:xkb_compose_state_reset(s->compose);return 0;
    default:break;
    }
    key_event(s,key,shift,repeat,0);commit(s,code,0);return 1;
}
static int replace_map(VoaWLInputState*s,struct xkb_keymap*map){
    struct xkb_state*state=map?xkb_state_new(map):NULL;
    if(!map||!state){xkb_keymap_unref(map);xkb_state_unref(state);return 0;}
    xkb_keymap_unref(s->map);xkb_state_unref(s->state);s->map=map;s->state=state;
    reset_repeat(s);xkb_compose_state_reset(s->compose);return 1;
}
static void press(VoaWLInputState*s,xkb_keycode_t code,int down,int64_t at){
    if(!down){if(s->repeatKey==code)reset_repeat(s);return;}
    reset_repeat(s);
    if(translate(s,code,0)&&s->repeatRate>0&&s->map&&xkb_keymap_key_repeats(s->map,code)){
        s->repeatKey=code;s->repeatNext=at+s->repeatDelay;
    }
}
static void set_repeat(VoaWLInputState*s,int rate,int delay){
    s->repeatRate=max_i(0,min_i(1000,rate));s->repeatDelay=max_i(0,min_i(10000,delay));if(!s->repeatRate)reset_repeat(s);
}
int voa_input_timeout(VoaWLInputState*s,int timeout,int64_t at){
    timeout=voa_data_timeout(s->data,timeout,at);
    if(!s->repeatKey||s->repeatRate<=0)return timeout;
    int64_t delta=s->repeatNext-at;if(delta<=0)return 0;if(delta<timeout)return (int)delta;return timeout;
}
void voa_input_tick(VoaWLInputState*s,int64_t at){
    voa_data_progress(s->data,at);
    if(!s->repeatKey||s->repeatRate<=0||at<s->repeatNext)return;
    if(!translate(s,s->repeatKey,1)){reset_repeat(s);return;}
    int interval=max_i(1,1000/s->repeatRate);
    s->repeatNext+=((at-s->repeatNext)/interval+1)*interval;
}
static void clear_map(VoaWLInputState*s){
    xkb_state_unref(s->state);xkb_keymap_unref(s->map);s->state=NULL;s->map=NULL;
    reset_repeat(s);xkb_compose_state_reset(s->compose);
}
static void k_keymap(void*d,struct wl_keyboard*k,uint32_t format,int32_t fd,uint32_t size){
    (void)k;VoaWLInputState*s=d;
    if(format!=WL_KEYBOARD_KEYMAP_FORMAT_XKB_V1||!size||size>16u*1024*1024){close(fd);clear_map(s);return;}
    struct stat info;if(fstat(fd,&info)<0||info.st_size<(off_t)size){close(fd);clear_map(s);return;}
    void *data=mmap(NULL,size,PROT_READ,MAP_PRIVATE,fd,0);close(fd);
    if(data==MAP_FAILED){clear_map(s);return;}
    struct xkb_keymap*map=NULL;
    if(((char*)data)[size-1]==0)map=xkb_keymap_new_from_string(s->context,data,XKB_KEYMAP_FORMAT_TEXT_V1,XKB_KEYMAP_COMPILE_NO_FLAGS);
    munmap(data,size);
    if(!replace_map(s,map))clear_map(s);
}
static void k_enter(void*d,struct wl_keyboard*k,uint32_t serial,struct wl_surface*surface,struct wl_array*keys){
    (void)k;(void)serial;(void)keys;VoaWLInputState*s=d;if(surface==s->surface){s->keyFocused=1;voa_data_focus(s->data,1);reset_repeat(s);xkb_compose_state_reset(s->compose);}
}
static void k_leave(void*d,struct wl_keyboard*k,uint32_t serial,struct wl_surface*surface){
    (void)k;(void)serial;VoaWLInputState*s=d;if(surface==s->surface){s->keyFocused=0;focus_lost(s);}
}
static void k_key(void*d,struct wl_keyboard*k,uint32_t serial,uint32_t time,uint32_t key,uint32_t state){
    (void)k;(void)time;VoaWLInputState*s=d;
    if(s->keyFocused&&key<=UINT32_MAX-8){int64_t at=now_ms();if(state==WL_KEYBOARD_KEY_STATE_PRESSED)voa_data_serial(s->data,serial,at);press(s,key+8,state==WL_KEYBOARD_KEY_STATE_PRESSED,at);}
}
static void k_modifiers(void*d,struct wl_keyboard*k,uint32_t serial,uint32_t depressed,uint32_t latched,uint32_t locked,uint32_t group){
    (void)k;(void)serial;VoaWLInputState*s=d;if(s->state)xkb_state_update_mask(s->state,depressed,latched,locked,0,0,group);
}
static void k_repeat(void*d,struct wl_keyboard*k,int32_t rate,int32_t delay){(void)k;set_repeat(d,rate,delay);}
static const struct wl_keyboard_listener keyboard_listener={.keymap=k_keymap,.enter=k_enter,.leave=k_leave,.key=k_key,.modifiers=k_modifiers,.repeat_info=k_repeat};
static void pointer_close(VoaWLInputState*s){
    if(!s->pointer)return;
    voa_decor_cancel(s->decor,0);s->decorSurface=NULL;
    cancel_type(s,1);s->pointerFocused=0;s->enterSerial=0;
    if(wl_pointer_get_version(s->pointer)>=WL_POINTER_RELEASE_SINCE_VERSION)wl_pointer_release(s->pointer);else wl_pointer_destroy(s->pointer);
    s->pointer=NULL;s->axis=0;s->discrete=s->value120=0;s->hasDiscrete=s->has120=0;cursor_drop(s);
}
static void keyboard_close(VoaWLInputState*s){
    if(!s->keyboard)return;
    if(s->keyFocused)focus_lost(s);
    s->keyFocused=0;clear_map(s);
    if(wl_keyboard_get_version(s->keyboard)>=WL_KEYBOARD_RELEASE_SINCE_VERSION)wl_keyboard_release(s->keyboard);else wl_keyboard_destroy(s->keyboard);
    s->keyboard=NULL;
}
static void touch_close(VoaWLInputState*s){
    if(!s->touch)return;
    voa_decor_cancel(s->decor,1);s->decorTouchActive=0;
    cancel_type(s,2);
    if(wl_touch_get_version(s->touch)>=WL_TOUCH_RELEASE_SINCE_VERSION)wl_touch_release(s->touch);else wl_touch_destroy(s->touch);
    s->touch=NULL;
}
static void seat_caps(void*d,struct wl_seat*seat,uint32_t caps){
    VoaWLInputState*s=d;
    if((caps&WL_SEAT_CAPABILITY_POINTER)&&!s->pointer){s->pointer=wl_seat_get_pointer(seat);if(s->pointer)wl_pointer_add_listener(s->pointer,&pointer_listener,s);}
    else if(!(caps&WL_SEAT_CAPABILITY_POINTER))pointer_close(s);
    if((caps&WL_SEAT_CAPABILITY_KEYBOARD)&&!s->keyboard){s->keyboard=wl_seat_get_keyboard(seat);if(s->keyboard)wl_keyboard_add_listener(s->keyboard,&keyboard_listener,s);}
    else if(!(caps&WL_SEAT_CAPABILITY_KEYBOARD))keyboard_close(s);
    if((caps&WL_SEAT_CAPABILITY_TOUCH)&&!s->touch){s->touch=wl_seat_get_touch(seat);if(s->touch)wl_touch_add_listener(s->touch,&touch_listener,s);}
    else if(!(caps&WL_SEAT_CAPABILITY_TOUCH))touch_close(s);
}
static void seat_name(void*d,struct wl_seat*seat,const char*n){(void)d;(void)seat;(void)n;}
static const struct wl_seat_listener seat_listener={.capabilities=seat_caps,.name=seat_name};
VoaWLInputState*voa_input_new(void){
    VoaWLInputState*s=calloc(1,sizeof(*s));if(!s)return NULL;s->scale120=120;
    s->context=xkb_context_new(XKB_CONTEXT_NO_FLAGS);if(!s->context){free(s);return NULL;}
    const char*locale=getenv("LC_ALL");if(!locale||!*locale)locale=getenv("LC_CTYPE");if(!locale||!*locale)locale=getenv("LANG");if(!locale||!*locale)locale="C.UTF-8";
    struct xkb_compose_table*t=xkb_compose_table_new_from_locale(s->context,locale,XKB_COMPOSE_COMPILE_NO_FLAGS);
    if(!t)t=xkb_compose_table_new_from_locale(s->context,"C.UTF-8",XKB_COMPOSE_COMPILE_NO_FLAGS);
    if(t){s->compose=xkb_compose_state_new(t,XKB_COMPOSE_STATE_NO_FLAGS);xkb_compose_table_unref(t);}
    if(!s->compose){xkb_context_unref(s->context);free(s);return NULL;}
    s->data=voa_data_new(s);if(!s->data){xkb_compose_state_unref(s->compose);xkb_context_unref(s->context);free(s);return NULL;}
    s->ime=voa_ime_new(s);if(!s->ime){voa_data_close(s->data);xkb_compose_state_unref(s->compose);xkb_context_unref(s->context);free(s);return NULL;}
    return s;
}
VoaWLIME *voa_input_ime(VoaWLInputState*s){return s->ime;}
int voa_input_bind(VoaWLInputState*s,struct wl_registry*r,uint32_t name,uint32_t version){
    if(s->seat)return 1;
    s->seat=wl_registry_bind(r,name,&wl_seat_interface,min_i(version,8));if(!s->seat)return 0;
    s->seatName=name;voa_ime_seat(s->ime,s->seat);voa_data_bind(s->data,s->dataManager,s->seat);return wl_seat_add_listener(s->seat,&seat_listener,s)>=0;
}
void voa_input_remove(VoaWLInputState*s,uint32_t name){
    voa_ime_remove(s->ime,name);
    if(!s->seat||s->seatName!=name)return;
    voa_ime_seat(s->ime,NULL);
    voa_data_bind(s->data,s->dataManager,NULL);
    pointer_close(s);keyboard_close(s);touch_close(s);
    if(wl_seat_get_version(s->seat)>=WL_SEAT_RELEASE_SINCE_VERSION)wl_seat_release(s->seat);else wl_seat_destroy(s->seat);
    s->seat=NULL;s->seatName=0;
}
void voa_input_close(VoaWLInputState*s){
    if(!s)return;
    voa_input_remove(s,s->seatName);cursor_drop(s);voa_data_close(s->data);voa_ime_close(s->ime);
    for(size_t i=0;i<s->count;i++)free(s->queue[(s->head+i)%s->capacity].payload);
    free(s->queue);xkb_compose_state_unref(s->compose);xkb_state_unref(s->state);xkb_keymap_unref(s->map);xkb_context_unref(s->context);free(s);
}
int voa_input_fixture_layout(VoaWLInputState*s,const char*layout,const char*variant){
    struct xkb_rule_names names={.layout=layout,.variant=variant};
    return replace_map(s,xkb_keymap_new_from_names(s->context,&names,XKB_KEYMAP_COMPILE_NO_FLAGS));
}
int voa_input_fixture_mods(VoaWLInputState*s,int shift,int ctrl,int altgr,int group){
    if(!s->state)return 0;
    xkb_mod_mask_t mask=0;const char*names[]={XKB_MOD_NAME_SHIFT,XKB_MOD_NAME_CTRL,"Mod5"};int flags[]={shift,ctrl,altgr};
    for(int i=0;i<3;i++)if(flags[i]){xkb_mod_index_t m=xkb_keymap_mod_get_index(s->map,names[i]);if(m==XKB_MOD_INVALID||m>=32)return 0;mask|=1u<<m;}
    xkb_state_update_mask(s->state,mask,0,0,0,0,group);return 1;
}
int voa_input_fixture_key(VoaWLInputState*s,const char*name,int down,int64_t at){
    if(!s->map)return 0;
    xkb_keycode_t k=xkb_keymap_key_by_name(s->map,name);if(k==XKB_KEYCODE_INVALID)return 0;
    press(s,k,down,at);return !s->failed;
}
int voa_input_fixture_pointer(VoaWLInputState*s,int kind,int type,uint64_t id,double x,double y){
    if(kind==8)focus_lost(s);else if(kind==11){Contact*c=find(s,type,id);if(c)pointer_event(s,11,type,id,c->x,c->y);}
    else if(kind==2||kind==6||kind==7)pointer_event(s,kind,type,id,x,y);else return 0;
    return !s->failed;
}
void voa_input_fixture_repeat(VoaWLInputState*s,int rate,int delay){set_repeat(s,rate,delay);}
int voa_input_fixture_wheel(VoaWLInputState*s,double x,double y,double axis,int32_t discrete,int32_t value120){
    s->x=x;s->y=y;s->axis=axis;s->discrete=discrete;s->hasDiscrete=discrete!=0;s->value120=value120;s->has120=value120!=0;axis_frame(s);return !s->failed;
}

void voa_input_fixture_touch_cancel(VoaWLInputState*s){t_cancel(s,NULL);}

void voa_input_data_manager(VoaWLInputState*s,struct wl_data_device_manager*m){
    s->dataManager=m;voa_data_bind(s->data,m,s->seat);voa_data_focus(s->data,s->keyFocused);
}
int voa_input_data_fds(VoaWLInputState*s,struct pollfd*p,int cap){return voa_data_fds(s->data,p,cap);}
int voa_input_clipboard(VoaWLInputState*s,uint64_t id,int write,const char*text,size_t size,int64_t at){return voa_data_request(s->data,id,write,text,size,at);}
void voa_input_fixture_data_enable(VoaWLInputState*s){voa_data_fixture(s->data);}
void voa_input_fixture_data_focus(VoaWLInputState*s,int focused){voa_data_focus(s->data,focused);}
void voa_input_fixture_data_serial(VoaWLInputState*s,uint32_t serial,int64_t at){voa_data_serial(s->data,serial,at);}
int voa_input_fixture_data_confirm(VoaWLInputState*s,int mode){return voa_data_fixture_confirm(s->data,mode);}
int voa_input_fixture_data_read(VoaWLInputState*s,uint64_t id,int64_t at){return voa_data_fixture_read(s->data,id,at);}
int voa_input_fixture_data_send(VoaWLInputState*s,int64_t at){return voa_data_fixture_send(s->data,at);}

void voa_input_drop_suspend(VoaWLInputState*s,int suspended){voa_data_suspend(s->data,suspended);}
int voa_input_drop_zones(VoaWLInputState*s,const VoaWLDropZone*z,size_t n){return voa_data_drop_zones(s->data,z,n);}
int voa_input_drop_ack(VoaWLInputState*s,uint64_t serial,int accepted){return voa_data_drop_ack(s->data,serial,accepted,now_ms());}
int voa_input_fixture_drop_enter(VoaWLInputState*s,int formats,int copy,double x,double y){return voa_data_fixture_drop_enter(s->data,formats,copy,x,y);}
int voa_input_fixture_drop_begin(VoaWLInputState*s,int64_t at){return voa_data_fixture_drop_begin(s->data,at);}
void voa_input_fixture_drop_leave(VoaWLInputState*s){voa_data_fixture_drop_leave(s->data);}
uint64_t voa_input_fixture_drop_finished(VoaWLInputState*s){return voa_data_fixture_drop_finished(s->data);}
