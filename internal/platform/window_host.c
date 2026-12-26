//go:build !android && (linux || (windows && amd64))

#include "window_host.h"
#include <stdlib.h>
#include <string.h>
#include <stdio.h>
#include <math.h>
#include <time.h>
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <windowsx.h>
#include <imm.h>
#define COBJMACROS
#include <ole2.h>
#include <shellapi.h>
#include <shlobj.h>
#else
#include <xcb/xcb.h>
#include <xcb-imdkit/imclient.h>
#include <xcb-imdkit/encoding.h>
#include <xcb/randr.h>
#include <X11/keysym.h>
#include <xcb/xkb.h>
#include <xcb/xinput.h>
#include <X11/cursorfont.h>
#include <xkbcommon/xkbcommon.h>
#include <xkbcommon/xkbcommon-x11.h>
#include <xkbcommon/xkbcommon-compose.h>
#include <unistd.h>
#include <fcntl.h>
#include <poll.h>
#include <errno.h>
#include <limits.h>
#include <pthread.h>
#endif

extern void voaLiveFrame(uintptr_t handle);

enum { VOA_MOUSE=1, VOA_TOUCH=2, VOA_PEN=3 };
typedef struct { uint64_t id; int type,primary; double x,y; } VoaContact;
struct VoaHost {
    int w,h,dirty,closing,failed,fixture,armed,running,woken,suspended,budget;
    double scale;
    uintptr_t live;
    uint16_t surrogate;
 uint64_t imeGeneration,imeSession,imeActive,imeSerial;
 int imeGate,imeForward,imeRetiring;
 int imeX,imeY,imeW,imeH;
    VoaHostInput *queue;
    size_t capacity,head,count,payloadBytes;
    VoaContact contacts[64];
    size_t contactCount;
    int pointerOwned,cursorShape;
 VoaDropZone dropZones[256];size_t dropZoneCount;uint64_t dropSerial;
    char *clipboardText; size_t clipboardSize;
    uint64_t clipboardRequest,clipboardDeadline;
    int clipboardWrite;
    char *clipboardPending; size_t clipboardPendingSize;

#ifdef _WIN32
    DWORD owner;
    HWND hwnd;
    HINSTANCE instance;
    DPI_AWARENESS_CONTEXT previousDPI;
    int modal,registered,captured;
    WCHAR className[64];
    HANDLE wakeEvent;
    HCURSOR cursor;
 void *dropTarget;int dropRegistered,oleReady;
#else
    pthread_t owner;
    xcb_xim_t *xim; xcb_xic_t xic; uint32_t ximStyle; uint64_t ximGeneration,ximCreating;
    int ximConnected,ximFocused,ximClosing,ximWaiting,ximPlacePending,ximPlaceDirty,ximQuerying;
    uint64_t ximPlaceDeadline;
    uint64_t ximDeadline;
    xcb_key_press_event_t ximKeys[64]; size_t ximKeyCount;
    xcb_connection_t *conn;
    xcb_window_t window,root;
    xcb_atom_t protocols,deleteWindow;
    int pipefd[2];
    struct xkb_context *keyContext;
    struct xkb_keymap *keymap;
    struct xkb_state *keyState;
    struct xkb_compose_state *compose;
    int32_t keyDevice;
    uint8_t keyEvent,lastRelease,pressed[256],randrEvent,xiOpcode,xiTouch;
    xcb_cursor_t cursor;
    uint32_t releaseTime;
    xcb_atom_t clipboardAtom,clipboardUTF8,clipboardTargets,clipboardINCR,clipboardProperty;
    xcb_window_t clipboardReader;
 xcb_atom_t xdAware,xdEnter,xdPosition,xdStatus,xdLeave,xdDrop,xdFinished,xdSelection,xdTypes,xdCopy,xdURI,xdText,xdActions;
 xcb_window_t xdSource,xdReader;int xdVersion,xdOffered,xdFormat,xdIncremental,xdCanCopy;double xdX,xdY;
 xcb_atom_t xdTarget;VoaDropZone xdZone;char *xdData;size_t xdSize;uint64_t xdDeadline,xdAwaitSerial;
    int clipboardIncremental;
    struct {xcb_window_t window; xcb_atom_t property; size_t offset,size; char *data; uint64_t deadline;} clipboardSends[8];
#endif
};

static void record_owner(VoaHost *h){
#ifdef _WIN32
    h->owner=GetCurrentThreadId();
#else
    h->owner=pthread_self();
#endif
}
static int on_owner(VoaHost *h){
#ifdef _WIN32
    return h->owner==GetCurrentThreadId();
#else
    return pthread_equal(h->owner,pthread_self())!=0;
#endif
}

// Borrow native handles only while the host remains alive on its owner.
int voa_host_gpu_handles(VoaHost *h,uintptr_t *connection,uintptr_t *window){
    if(!h||!on_owner(h)||h->fixture||!connection||!window)return 0;
#ifdef _WIN32
    *connection=(uintptr_t)h->instance;*window=(uintptr_t)h->hwnd;
#else
    *connection=(uintptr_t)h->conn;*window=(uintptr_t)h->window;
#endif
    return *connection&&*window;
}

// The owner collects input into a FIFO even while the application is blocked.
// Only adjacent motion is eligible for coalescing, at the consumer boundary.
// Overflow fails closed rather than silently dropping a key or release.
static int enqueue(VoaHost *h,VoaHostInput e) {
    if(h->closing||h->failed)return 0;
    if(e.payload_size>1048576||h->payloadBytes+e.payload_size>4194304){h->failed=1;return 0;}
    if(h->count==h->capacity){
        size_t cap=h->capacity?h->capacity*2:64;
        if(cap>65536){h->failed=1;return 0;}
        VoaHostInput *q=malloc(cap*sizeof(*q));
        if(!q){h->failed=1;return 0;}
        for(size_t i=0;i<h->count;i++)q[i]=h->queue[(h->head+i)%h->capacity];
        free(h->queue);h->queue=q;h->capacity=cap;h->head=0;
    }
    h->queue[(h->head+h->count)%h->capacity]=e;h->count++;h->payloadBytes+=e.payload_size;
    return 1;
}
static uint64_t clipboard_now(void);
static int dequeue(VoaHost *h,int latest,VoaHostInput *out){
    if(!h->count)return 0;
    do{
        *out=h->queue[h->head];
        h->head=(h->head+1)%h->capacity;h->count--;h->payloadBytes-=out->payload_size;
    }while(latest&&out->kind==6&&h->count&&h->queue[h->head].kind==6&&
        h->queue[h->head].pointer_id==out->pointer_id&&
        h->queue[h->head].pointer_type==out->pointer_type&&
        h->queue[h->head].primary==out->primary);
    if(out->kind==13){
        uint64_t now=clipboard_now();
        int expired=now>=out->drop_deadline;
#ifndef _WIN32
        if(!h->fixture&&h->xdAwaitSerial!=out->drop_serial)expired=1;
#endif
        if(expired){free(out->payload);memset(out,0,sizeof(*out));return 3;}
        out->drop_deadline-=now;
    }
    return out->kind;
}
// Payload ownership is transferred to the queue only on successful admission.
static int enqueue_text(VoaHost *h,VoaHostInput e,const char *text,size_t size){
    if(size>1048576||(!text&&size)||(size&&e.kind!=4&&e.kind!=12&&e.kind!=13&&e.kind!=14&&e.kind!=15))return 0;
    e.payload=NULL;e.payload_size=0;
    if(size){
        e.payload=malloc(size);if(!e.payload)return 0;
        memcpy(e.payload,text,size);e.payload_size=size;
    }
    if(!enqueue(h,e)){free(e.payload);return 0;}
    return 1;
}
int voa_host_inject_text(VoaHost *h,VoaHostInput e,const char *text,size_t size){
    if(!on_owner(h))return 0;
    return enqueue_text(h,e,text,size);
}
static void native_ime_policy(VoaHost*,uint64_t,int);
static void native_ime_place(VoaHost*);
// Capture the context generation once when the OS starts a composition.
static int ime_start(VoaHost *h){
    if(h->imeRetiring)return 0;
    h->imeActive=h->imeGeneration;
    return h->imeActive!=0;
}
static int ime_commit(VoaHost *h,const char *text,size_t size){
    if(h->imeRetiring||!h->imeActive||h->imeActive!=h->imeGeneration||!size||size>1048576)return 0;
    VoaHostInput e={0};e.kind=14;e.ime_generation=h->imeActive;e.ime_serial=++h->imeSerial;
    h->imeActive=0;h->imeGate=1;
    if(!e.ime_serial||!enqueue_text(h,e,text,size)){h->failed=1;return 0;}
    return 1;
}
int voa_host_ime_focus(VoaHost *h,uint64_t session,uint64_t generation,int x,int y,int w,int height){
    if(!on_owner(h)||h->closing||h->failed)return 0;
    if(generation&&(!session||x<0||y<0||w<1||height<1||x>=h->w||y>=h->h))return 0;
    uint64_t old=h->imeGeneration;
    if(old!=generation||session!=h->imeSession){
        int keep=session&&session==h->imeSession;
        h->imeActive=0;h->imeGeneration=generation;h->imeSession=session;native_ime_policy(h,old,keep);
    }
    if(h->imeX!=x||h->imeY!=y||h->imeW!=w||h->imeH!=height||old!=generation){
        h->imeX=x;h->imeY=y;h->imeW=w;h->imeH=height;native_ime_place(h);
    }
    return !h->failed;
}
int voa_host_ime_fixture(VoaHost *h,int op,const char *data,size_t size){
    if(!h->fixture||!on_owner(h))return 0;
    if(op==1)return ime_start(h);
    if(op==2)return ime_commit(h,data,size);
    if(op==3){h->imeActive=0;return 1;}
    return 0;
}
static void clipboard_result(VoaHost *h,uint64_t id,int ok,const char *text,size_t n){
    VoaHostInput e={0};e.kind=12;e.clipboard_id=id;e.clipboard_ok=ok;
    if(!enqueue_text(h,e,text,n))h->failed=1;
}
// Higher layers publish only visible drop rectangles after presentation.
// The native owner never consults mutable Go application state from a callback.
static int drop_match(VoaHost *h,double x,double y,int offered,VoaDropZone *zone){
    if(h->closing||h->failed||h->suspended)return 0;
    for(size_t i=h->dropZoneCount;i>0;i--){
        VoaDropZone z=h->dropZones[i-1];
        if(x>=z.x&&y>=z.y&&x<z.x+z.w&&y<z.y+z.h){*zone=z;int supported=offered&z.formats;return supported&2?2:supported&1?1:0;}
    }
    return 0;
}
static int drop_emit(VoaHost *h,VoaDropZone z,int format,int uriList,const char *data,size_t size){
    if(!size||size>1048576||!data||!z.id||!z.revision||(format!=1&&format!=2)||!(z.formats&format))return 0;
    VoaHostInput e={0};e.kind=13;e.drop_id=z.id;e.drop_revision=z.revision;e.drop_serial=++h->dropSerial;e.drop_deadline=clipboard_now()+2000;e.drop_format=format;e.drop_uri_list=uriList;
    if(!e.drop_serial){h->failed=1;return 0;}
    return enqueue_text(h,e,data,size);
}
static int native_drop_advertise(VoaHost*,int);
int voa_host_drop_zones(VoaHost *h,const VoaDropZone *zones,size_t count){
    if(!on_owner(h)||h->closing||h->failed||count>256||(!zones&&count))return 0;
    for(size_t i=0;i<count;i++){
        VoaDropZone z=zones[i];if(!z.id||!z.revision||z.formats<1||z.formats>3||!isfinite(z.x)||!isfinite(z.y)||!isfinite(z.w)||!isfinite(z.h)||z.w<=0||z.h<=0)return 0;
    }
    if(!h->fixture&&!!count!=!!h->dropZoneCount&&!native_drop_advertise(h,count!=0))return 0;
    if(count){memcpy(h->dropZones,zones,count*sizeof(*zones));}h->dropZoneCount=count;
    return 1;
}
int voa_host_drop_fixture(VoaHost *h,double x,double y,int formats,int uriList,const char *data,size_t size){
    if(!h->fixture||!on_owner(h))return 0;
    VoaDropZone zone;int accepted=drop_match(h,x,y,formats,&zone);
    if(!accepted)return 0;
    return drop_emit(h,zone,accepted,uriList,data,size);
}
static uint64_t clipboard_now(void){
#ifdef _WIN32
    return GetTickCount64();
#else
    struct timespec t;clock_gettime(CLOCK_MONOTONIC,&t);return (uint64_t)t.tv_sec*1000+t.tv_nsec/1000000;
#endif
}
static void clipboard_wait_clear(VoaHost *h){
    free(h->clipboardPending);h->clipboardPending=NULL;h->clipboardPendingSize=0;
    h->clipboardRequest=0;h->clipboardDeadline=0;
}
static void clipboard_done(VoaHost *h,int ok,const char *text,size_t size){
    if(h->clipboardRequest)clipboard_result(h,h->clipboardRequest,ok,text,size);
    clipboard_wait_clear(h);
}
static void live_frame(VoaHost *h){
    if(!on_owner(h)||!h->armed||h->running||!h->live||h->closing||h->failed||h->suspended)return;
    h->running=1;voaLiveFrame(h->live);h->running=0;
}
static void expose(VoaHost *h){h->dirty=1;live_frame(h);}
static void size_changed(VoaHost *h,int w,int height){
    if(w>0&&height>0){h->w=w;h->h=height;}
    expose(h);
}
static void input(VoaHost *h,int kind,int x,int y){
    VoaHostInput e={0};e.kind=kind;e.x=x;e.y=y;enqueue(h,e);
}
// The native host owns pointer lifetime before queue delivery. A late up
// after focus/capture loss must never become a click in the existing UI.
static VoaContact *find_contact(VoaHost *h,int type,uint64_t id){
    for(size_t i=0;i<h->contactCount;i++)if(h->contacts[i].type==type&&h->contacts[i].id==id)return &h->contacts[i];
    return NULL;
}
static void pointer_event(VoaHost *h,int kind,int type,uint64_t id,double x,double y){
    VoaContact *p=find_contact(h,type,id);
    if(kind==7){
        if(p)return;
        if(h->contactCount==sizeof(h->contacts)/sizeof(*h->contacts)){h->failed=1;return;}
        p=&h->contacts[h->contactCount++];*p=(VoaContact){id,type,!h->pointerOwned,x,y};
        if(p->primary)h->pointerOwned=1;
    }else if(!p&&(kind!=6||type!=VOA_MOUSE))return;
    VoaHostInput e={0};e.kind=kind;e.pointer_type=type;e.pointer_id=id;
    e.primary=p?p->primary:!h->pointerOwned;e.x=x;e.y=y;
    if(p){p->x=x;p->y=y;}
    if(kind==2||kind==11){
        if(p->primary)h->pointerOwned=0;
        size_t i=(size_t)(p-h->contacts);
        h->contacts[i]=h->contacts[--h->contactCount];
    }
    enqueue(h,e);
}
static void cancel_contact(VoaHost *h,int type,uint64_t id){
    VoaContact *p=find_contact(h,type,id);
    if(p)pointer_event(h,11,type,id,p->x,p->y);
}
static void cancel_contacts(VoaHost *h){
    while(h->contactCount){
        VoaContact p=h->contacts[h->contactCount-1];cancel_contact(h,p.type,p.id);
    }
}
int voa_host_pointer_fixture(VoaHost *h,int kind,int type,uint64_t id,double x,double y){
    if(!h->fixture||!on_owner(h)||type<VOA_MOUSE||type>VOA_PEN)return 0;
    if(kind==8){cancel_contacts(h);input(h,8,0,0);}
    else if(kind==11)cancel_contact(h,type,id);
    else if(kind==2||kind==6||kind==7)pointer_event(h,kind,type,id,x,y);
    else return 0;
    return !h->failed;
}
static void key(VoaHost *h,int code,int shift,int repeat,int ctrl){
    if(!code)return;
    VoaHostInput e={0};e.kind=5;if(h->imeForward){e.ime_generation=h->imeGeneration;h->imeGate=1;}e.key=code;e.shift=shift;e.repeat=repeat;e.ctrl=ctrl;enqueue(h,e);
}
static void unicode(VoaHost *h,uint32_t value){
    if(value<32||value==127||value>0x10ffff||(value>=0xd800&&value<=0xdfff))return;
    VoaHostInput e={0};e.kind=4;
    if(value<0x80)e.text[0]=(char)value;
    else if(value<0x800){e.text[0]=(char)(0xc0|(value>>6));e.text[1]=(char)(0x80|(value&63));}
    else if(value<0x10000){e.text[0]=(char)(0xe0|(value>>12));e.text[1]=(char)(0x80|((value>>6)&63));e.text[2]=(char)(0x80|(value&63));}
    else{e.text[0]=(char)(0xf0|(value>>18));e.text[1]=(char)(0x80|((value>>12)&63));e.text[2]=(char)(0x80|((value>>6)&63));e.text[3]=(char)(0x80|(value&63));}
    enqueue(h,e);
}
// Win32 sends UTF-16 code units. Commit a scalar exactly once, never an
// isolated surrogate. Keep this decoder shared with the headless fixture.
static void utf16(VoaHost *h,uint16_t unit){
    if(unit>=0xd800&&unit<=0xdbff){h->surrogate=unit;return;}
    uint32_t value=unit;
    if(unit>=0xdc00&&unit<=0xdfff&&h->surrogate)
        value=0x10000+((h->surrogate-0xd800)<<10)+(unit-0xdc00);
    h->surrogate=0;unicode(h,value);
}
static void wheel(VoaHost *h,double x,double y,double delta){
    VoaHostInput e={0};e.kind=10;e.x=x;e.y=y;e.wheel=delta;enqueue(h,e);
}
int voa_host_changed(VoaHost *h,int consume){int d=h->dirty;if(consume)h->dirty=0;return d;}
int voa_host_closing(VoaHost *h){return h->closing;}
int voa_host_suspended(VoaHost *h){return h->suspended;}
void voa_host_suspend_fixture(VoaHost *h,int suspended){if(h->fixture){h->suspended=suspended;if(suspended)cancel_contacts(h);else expose(h);}}
void voa_host_live(VoaHost *h,uintptr_t live){h->live=live;}
void voa_host_arm(VoaHost *h,int armed){h->armed=armed;}
int voa_host_expose(VoaHost *h){if(!on_owner(h)||h->closing||h->failed)return 0;expose(h);return 1;}
int voa_host_inject(VoaHost *h,VoaHostInput e){
    if(!on_owner(h))return 0;
    if(e.kind==1){h->closing=1;return 1;}
    return enqueue(h,e);
}

#ifdef _WIN32
#define VOA_WAKE (WM_APP+73)

// The existing ControlInput key numbers are the compatibility contract
// (ASCII/Unicode or a scancode with bit 30 set), not native OS virtual keys.
static int win_key(WPARAM k){
    const int scan=1<<30;
    if(k>=VK_F1&&k<=VK_F12)return scan+58+(int)(k-VK_F1);
    if(k>=VK_F13&&k<=VK_F24)return scan+104+(int)(k-VK_F13);
    if(k>=VK_NUMPAD1&&k<=VK_NUMPAD9)return scan+89+(int)(k-VK_NUMPAD1);
    switch(k){
    case VK_LEFT:return scan+80;case VK_RIGHT:return scan+79;
    case VK_UP:return scan+82;case VK_DOWN:return scan+81;
    case VK_HOME:return scan+74;case VK_END:return scan+77;
    case VK_PRIOR:return scan+75;case VK_NEXT:return scan+78;
    case VK_INSERT:return scan+73;case VK_DELETE:return 127;
    case VK_CAPITAL:return scan+57;case VK_NUMLOCK:return scan+83;case VK_SCROLL:return scan+71;
    case VK_SNAPSHOT:return scan+70;case VK_PAUSE:return scan+72;
    case VK_NUMPAD0:return scan+98;case VK_DECIMAL:return scan+99;
    case VK_DIVIDE:return scan+84;case VK_MULTIPLY:return scan+85;case VK_SUBTRACT:return scan+86;case VK_ADD:return scan+87;
    case VK_RETURN:return 13;
    case VK_TAB:case VK_SPACE:case VK_BACK:case VK_ESCAPE:return (int)k;
    default:{
        // MAPVK_VK_TO_CHAR is an unshifted character under the current
        // layout. The high bit marks a dead key; WM_CHAR owns actual text.
        UINT ch=MapVirtualKeyExW((UINT)k,MAPVK_VK_TO_CHAR,GetKeyboardLayout(0));
        if(ch&0x80000000)return 0;
        if(ch>='A'&&ch<='Z')ch+=32;
        return ch>=32&&ch!=127&&ch<=0x10ffff?(int)ch:0;
    }
    }
}
static void win_metrics(VoaHost *h){
    RECT rc;
    if(!IsIconic(h->hwnd)&&GetClientRect(h->hwnd,&rc)&&rc.right>0&&rc.bottom>0){h->w=rc.right;h->h=rc.bottom;}
    UINT dpi=GetDpiForWindow(h->hwnd);h->scale=dpi?dpi/96.0:1;
}
#include "window_ime_win.h"
static LRESULT CALLBACK wndproc(HWND hwnd,UINT msg,WPARAM wp,LPARAM lp){
    VoaHost *h=(VoaHost*)GetWindowLongPtrW(hwnd,GWLP_USERDATA);
    if(msg==WM_NCCREATE){
        h=(VoaHost*)((CREATESTRUCTW*)lp)->lpCreateParams;
        h->hwnd=hwnd;SetWindowLongPtrW(hwnd,GWLP_USERDATA,(LONG_PTR)h);
    }
    if(!h)return DefWindowProcW(hwnd,msg,wp,lp);
    switch(msg){
    case WM_CLOSE:h->closing=1;return 0;
    case WM_DESTROY:h->closing=1;return 0;
    case WM_NCDESTROY:SetWindowLongPtrW(hwnd,GWLP_USERDATA,0);break;
    case WM_SETCURSOR:if(LOWORD(lp)==HTCLIENT&&h->cursor){SetCursor(h->cursor);return TRUE;}break;
    case WM_ERASEBKGND:return 1; // Voa owns every client pixel.
    case WM_PAINT:{
        PAINTSTRUCT ps;BeginPaint(hwnd,&ps);EndPaint(hwnd,&ps);
        if(!IsIconic(hwnd))expose(h);
        return 0;
    }
    case WM_SIZE:
        h->suspended=wp==SIZE_MINIMIZED;
        if(h->suspended){cancel_contacts(h);h->captured=0;if(GetCapture()==hwnd)ReleaseCapture();}
        if(!h->suspended){win_metrics(h);expose(h);}
        return 0;
    case WM_DPICHANGED:{
        RECT *r=(RECT*)lp;
        h->scale=HIWORD(wp)/96.0;
        // The suggested physical rectangle preserves the logical viewport.
        SetWindowPos(hwnd,NULL,r->left,r->top,r->right-r->left,r->bottom-r->top,SWP_NOZORDER|SWP_NOACTIVATE);
        win_metrics(h);expose(h);return 0;
    }
    case WM_DISPLAYCHANGE:case WM_MOVE:win_metrics(h);h->dirty=1;break;
    case WM_ENTERSIZEMOVE:{h->modal=1;int rate=voa_host_refresh(h);UINT ms=(rate>=24&&rate<=1000)?(UINT)(1000/rate):16;SetTimer(hwnd,1,ms<10?10:ms,NULL);return 0;}
    case WM_EXITSIZEMOVE:KillTimer(hwnd,1);h->modal=0;expose(h);return 0;
    case WM_TIMER:if(wp==1&&h->modal){live_frame(h);return 0;}break;
    case VOA_WAKE:
        h->woken=1;live_frame(h);return 0;
    case WM_MOUSEMOVE:
        if(((ULONG_PTR)GetMessageExtraInfo()&0xffffff00u)!=0xff515700u)
            pointer_event(h,6,VOA_MOUSE,1,GET_X_LPARAM(lp),GET_Y_LPARAM(lp));
        return 0;
    case WM_LBUTTONDOWN:
        if(((ULONG_PTR)GetMessageExtraInfo()&0xffffff00u)==0xff515700u)return 0;
        pointer_event(h,7,VOA_MOUSE,1,GET_X_LPARAM(lp),GET_Y_LPARAM(lp));
        SetCapture(hwnd);h->captured=GetCapture()==hwnd;
        if(!h->captured)cancel_contact(h,VOA_MOUSE,1);
        return 0;
    case WM_LBUTTONUP:
        if(((ULONG_PTR)GetMessageExtraInfo()&0xffffff00u)==0xff515700u)return 0;
        h->captured=0;pointer_event(h,2,VOA_MOUSE,1,GET_X_LPARAM(lp),GET_Y_LPARAM(lp));
        if(GetCapture()==hwnd){ReleaseCapture();}return 0;
    case WM_POINTERDOWN:case WM_POINTERUPDATE:case WM_POINTERUP:{
        POINTER_INFO pi;UINT32 id=GET_POINTERID_WPARAM(wp);
        if(!GetPointerInfo(id,&pi))return DefWindowProcW(hwnd,msg,wp,lp);
        int type=pi.pointerType==PT_TOUCH?VOA_TOUCH:pi.pointerType==PT_PEN?VOA_PEN:0;
        if(!type)return DefWindowProcW(hwnd,msg,wp,lp);
        if(pi.pointerFlags&POINTER_FLAG_CANCELED){cancel_contact(h,type,id);return 0;}
        POINT p=pi.ptPixelLocation;ScreenToClient(hwnd,&p);
        pointer_event(h,msg==WM_POINTERDOWN?7:msg==WM_POINTERUP?2:6,type,id,p.x,p.y);
        return 0;
    }
    case WM_POINTERCAPTURECHANGED:{
        uint64_t id=GET_POINTERID_WPARAM(wp);
        cancel_contact(h,VOA_TOUCH,id);cancel_contact(h,VOA_PEN,id);return 0;
    }
    case WM_KILLFOCUS:
        win_ime_cancel(h);h->surrogate=0;cancel_contacts(h);h->captured=0;
        if(GetCapture()==hwnd){ReleaseCapture();}input(h,8,0,0);if(h->clipboardRequest)clipboard_done(h,0,NULL,0);return 0;
    case WM_CANCELMODE:
        cancel_contacts(h);h->captured=0;if(GetCapture()==hwnd){ReleaseCapture();}return 0;
    case WM_CAPTURECHANGED:
        h->captured=0;cancel_contact(h,VOA_MOUSE,1);return 0;
    case WM_MOUSEWHEEL:{
        POINT p={GET_X_LPARAM(lp),GET_Y_LPARAM(lp)};ScreenToClient(hwnd,&p);
        wheel(h,p.x,p.y,-64.0*GET_WHEEL_DELTA_WPARAM(wp)/WHEEL_DELTA);return 0;
    }
    case WM_KEYDOWN:if(h->imeActive||wp==VK_PROCESSKEY)return 0;key(h,win_key(wp),(GetKeyState(VK_SHIFT)&0x8000)!=0,(lp&(1L<<30))!=0,(GetKeyState(VK_CONTROL)&0x8000)!=0&&(GetKeyState(VK_MENU)&0x8000)==0);return 0;
    // TranslateMessage and the active OS keyboard layout own dead keys and
    // AltGr. A dead-key notification is not committed text.
    case WM_DEADCHAR:case WM_SYSDEADCHAR:h->surrogate=0;return 0;
    case WM_INPUTLANGCHANGE:
        h->surrogate=0;h->imeActive=0;
        win_ime_reset(h);
        break;
    case WM_IME_STARTCOMPOSITION:
        if(!ime_start(h))return 0;
        native_ime_place(h);break;
    case WM_IME_COMPOSITION:
        if(!h->imeGeneration||h->imeRetiring)return 0;
        if(lp&GCS_RESULTSTR){
            win_ime_result(h);
            lp&=~(LPARAM)(GCS_RESULTSTR|GCS_RESULTREADSTR|GCS_RESULTCLAUSE|GCS_RESULTREADCLAUSE);
            if(lp&GCS_COMPSTR)ime_start(h); // continued clause after partial result
            if(!lp)return 0;
        }
        return DefWindowProcW(hwnd,msg,wp,lp);
    case WM_IME_ENDCOMPOSITION:h->imeActive=0;break;
    case WM_IME_CHAR:return 0;
    case WM_CHAR:if(!h->imeActive)utf16(h,(uint16_t)wp);return 0;
    case WM_UNICHAR:
        if(wp==UNICODE_NOCHAR)return TRUE;
        h->surrogate=0;unicode(h,(uint32_t)wp);return 0;
    }
    return DefWindowProcW(hwnd,msg,wp,lp);
}
#include "window_clipboard_win.h"
#include "window_drop_win.h"
static int init_wake(VoaHost *h){h->wakeEvent=CreateEventW(NULL,FALSE,FALSE,NULL);return h->wakeEvent!=NULL;}
VoaHost *voa_host_open(const char *title,int w,int height){
    VoaHost *h=calloc(1,sizeof(*h));if(!h)return NULL;
    record_owner(h);h->w=w;h->h=height;h->scale=1;h->dirty=1;
    if(!init_wake(h))goto fail;
    // Restrict awareness to this locked owner thread; don't change the process.
    h->previousDPI=SetThreadDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
    if(!h->previousDPI)goto fail;
    h->instance=GetModuleHandleW(NULL);
    swprintf(h->className,64,L"VoaNativeHost-%p",(void*)h);
    WNDCLASSEXW wc={0};wc.cbSize=sizeof(wc);wc.lpfnWndProc=wndproc;wc.hInstance=h->instance;wc.hCursor=LoadCursorW(NULL,MAKEINTRESOURCEW(32512));wc.lpszClassName=h->className;
    if(!RegisterClassExW(&wc))goto fail;
    h->registered=1;
    WCHAR name[512];if(!MultiByteToWideChar(CP_UTF8,MB_ERR_INVALID_CHARS,title,-1,name,512))goto fail;
    UINT dpi=GetDpiForSystem();if(!dpi)dpi=96;
    RECT rc={0,0,MulDiv(w,dpi,96),MulDiv(height,dpi,96)};
    DWORD style=WS_OVERLAPPEDWINDOW;
    if(!AdjustWindowRectExForDpi(&rc,style,FALSE,0,dpi))goto fail;
    HWND hwnd=CreateWindowExW(0,h->className,name,style,CW_USEDEFAULT,CW_USEDEFAULT,rc.right-rc.left,rc.bottom-rc.top,NULL,NULL,h->instance,h);
    if(!hwnd)goto fail;
    ImmAssociateContextEx(hwnd,NULL,0);ShowWindow(hwnd,SW_SHOW);win_metrics(h);
    // Actual startup monitor can differ from system DPI.
    if(!voa_host_resize(h,(int)lround(w*h->scale),(int)lround(height*h->scale)))goto fail;
    return h;
fail:voa_host_close(h);return NULL;
}
void voa_host_close(VoaHost *h){
    if(!h)return;
    win_ime_cancel(h);win_drop_close(h);clipboard_wait_clear(h);free(h->clipboardText);
    if(h->hwnd){KillTimer(h->hwnd,1);DestroyWindow(h->hwnd);}
    if(h->registered)UnregisterClassW(h->className,h->instance);
    if(h->previousDPI)SetThreadDpiAwarenessContext(h->previousDPI);
    if(h->wakeEvent)CloseHandle(h->wakeEvent);
    for(size_t i=0;i<h->count;i++)free(h->queue[(h->head+i)%h->capacity].payload);
    free(h->queue);free(h);
}
const char *voa_host_name(VoaHost *h){return h->fixture?"fixture":"win32";}
VoaCPUSurface *voa_host_surface(VoaHost *h){return voa_cpu_open_handle((uintptr_t)h->hwnd,NULL);}
int voa_host_refresh(VoaHost *h){
    if(!h->hwnd)return 0;
    MONITORINFOEXW mi={0};mi.cbSize=sizeof(mi);
    DEVMODEW dm={0};dm.dmSize=sizeof(dm);
    if(GetMonitorInfoW(MonitorFromWindow(h->hwnd,MONITOR_DEFAULTTONEAREST),(MONITORINFO*)&mi)&&EnumDisplaySettingsW(mi.szDevice,ENUM_CURRENT_SETTINGS,&dm))return (int)dm.dmDisplayFrequency;
    return 0;
}
int voa_host_resize(VoaHost *h,int w,int height){
    if(h->fixture){size_changed(h,w,height);return 1;}
    RECT rc={0,0,w,height};UINT dpi=GetDpiForWindow(h->hwnd);
    if(!AdjustWindowRectExForDpi(&rc,(DWORD)GetWindowLongPtrW(h->hwnd,GWL_STYLE),FALSE,0,dpi))return 0;
    return SetWindowPos(h->hwnd,NULL,0,0,rc.right-rc.left,rc.bottom-rc.top,SWP_NOMOVE|SWP_NOZORDER|SWP_NOACTIVATE)!=0;
}
int voa_host_wake(VoaHost *h){
    if(h->fixture)return SetEvent(h->wakeEvent)!=0;
    // Posted window message is dispatched even in the Win32 sizing loop.
    return PostMessageW(h->hwnd,VOA_WAKE,0,0)!=0;
}
int voa_host_pump(VoaHost *h){
    if(h->fixture)return !h->failed;
    MSG m;
    // Limit each batch to ensure a busy input producer cannot starve frames.
    h->budget=0;int i=0;
    for(;i<256&&PeekMessageW(&m,NULL,0,0,PM_REMOVE);i++){
        if(m.message==WM_QUIT){h->closing=1;break;}
        TranslateMessage(&m);DispatchMessageW(&m);
    }
    h->budget=i==256;win_clipboard_tick(h);return !h->failed;
}
static void wait_native(VoaHost *h,int timeout){
    if(h->fixture){if(WaitForSingleObject(h->wakeEvent,timeout)==WAIT_OBJECT_0)h->woken=1;return;}
    DWORD r=MsgWaitForMultipleObjectsEx(0,NULL,timeout,QS_ALLINPUT,MWMO_INPUTAVAILABLE);
    if(r==WAIT_FAILED)h->failed=1;
}
static void poll_wake(VoaHost *h){if(h->fixture&&WaitForSingleObject(h->wakeEvent,0)==WAIT_OBJECT_0)h->woken=1;}
#else
static int checked(xcb_connection_t *c,xcb_void_cookie_t req){xcb_generic_error_t *e=xcb_request_check(c,req);int ok=!e&&!xcb_connection_has_error(c);free(e);return ok;}
static xcb_atom_t atom(VoaHost *h,const char *s){
    xcb_intern_atom_reply_t *r=xcb_intern_atom_reply(h->conn,xcb_intern_atom(h->conn,0,strlen(s),s),NULL);
    xcb_atom_t a=r?r->atom:0;free(r);return a;
}
#include "window_clipboard_x11.h"
#include "window_drop_x11.h"

static int init_wake(VoaHost *h){
    h->pipefd[0]=h->pipefd[1]=-1;
    if(pipe(h->pipefd)!=0)return 0;
    for(int i=0;i<2;i++)if(fcntl(h->pipefd[i],F_SETFL,O_NONBLOCK)<0||fcntl(h->pipefd[i],F_SETFD,FD_CLOEXEC)<0)return 0;
    return 1;
}
static void x_scale(VoaHost *h){
    // Xft.dpi is a desktop logical scale, not a monitor's physical PPI.
    xcb_get_property_reply_t *r=xcb_get_property_reply(h->conn,xcb_get_property(h->conn,0,h->root,XCB_ATOM_RESOURCE_MANAGER,XCB_ATOM_STRING,0,16384),NULL);
    if(!r)return;
    int n=xcb_get_property_value_length(r);char *s=malloc((size_t)n+1);
    if(s){memcpy(s,xcb_get_property_value(r),n);s[n]=0;char *p=strstr(s,"Xft.dpi:");double dpi=0;double scale=1;
        if(p&&sscanf(p+8,"%lf",&dpi)==1&&dpi>=48&&dpi<=768)scale=dpi/96;
        if(scale!=h->scale){h->scale=scale;h->dirty=1;}
        free(s);
    }
    free(r);
}
static void x_key_reset(VoaHost *h){
    memset(h->pressed,0,sizeof(h->pressed));h->lastRelease=0;
    if(h->compose)xkb_compose_state_reset(h->compose);
}
static void x_key_close(VoaHost *h){
    xkb_compose_state_unref(h->compose);xkb_state_unref(h->keyState);
    xkb_keymap_unref(h->keymap);xkb_context_unref(h->keyContext);
}
static int x_key_context(VoaHost *h){
    h->keyContext=xkb_context_new(XKB_CONTEXT_NO_FLAGS);
    if(!h->keyContext)return 0;
    const char *locale=getenv("LC_ALL");
    if(!locale||!*locale)locale=getenv("LC_CTYPE");
    if(!locale||!*locale)locale=getenv("LANG");
    if(!locale||!*locale)locale="C.UTF-8";
    struct xkb_compose_table *t=xkb_compose_table_new_from_locale(h->keyContext,locale,XKB_COMPOSE_COMPILE_NO_FLAGS);
    if(!t)t=xkb_compose_table_new_from_locale(h->keyContext,"C.UTF-8",XKB_COMPOSE_COMPILE_NO_FLAGS);
    if(!t)return 0;
    h->compose=xkb_compose_state_new(t,XKB_COMPOSE_STATE_NO_FLAGS);
    xkb_compose_table_unref(t);return h->compose!=NULL;
}
static int x_key_replace(VoaHost *h,struct xkb_keymap *map,struct xkb_state *state){
    if(!map||!state){xkb_state_unref(state);xkb_keymap_unref(map);return 0;}
    xkb_state_unref(h->keyState);xkb_keymap_unref(h->keymap);
    h->keymap=map;h->keyState=state;x_key_reset(h);return 1;
}
static int x_keys(VoaHost *h){
    int32_t device=xkb_x11_get_core_keyboard_device_id(h->conn);
    if(device<0)return 0;
    struct xkb_keymap *map=xkb_x11_keymap_new_from_device(h->keyContext,h->conn,device,XKB_KEYMAP_COMPILE_NO_FLAGS);
    struct xkb_state *state=map?xkb_x11_state_new_from_device(map,h->conn,device):NULL;
    if(!x_key_replace(h,map,state))return 0;
    if(device!=h->keyDevice){
        uint16_t events=XCB_XKB_EVENT_TYPE_NEW_KEYBOARD_NOTIFY|XCB_XKB_EVENT_TYPE_MAP_NOTIFY;
        uint16_t parts=XCB_XKB_MAP_PART_KEY_TYPES|XCB_XKB_MAP_PART_KEY_SYMS|XCB_XKB_MAP_PART_MODIFIER_MAP|XCB_XKB_MAP_PART_EXPLICIT_COMPONENTS|XCB_XKB_MAP_PART_KEY_ACTIONS|XCB_XKB_MAP_PART_KEY_BEHAVIORS|XCB_XKB_MAP_PART_VIRTUAL_MODS|XCB_XKB_MAP_PART_VIRTUAL_MOD_MAP;
        xcb_xkb_select_events_details_t details={0};
        if(!checked(h->conn,xcb_xkb_select_events_aux_checked(h->conn,device,events,0,events,parts,parts,&details)))return 0;
        h->keyDevice=device;
    }
    return 1;
}
static int x_key_init(VoaHost *h){
    h->keyDevice=-1;
    return x_key_context(h)&&xkb_x11_setup_xkb_extension(h->conn,XKB_X11_MIN_MAJOR_XKB_VERSION,XKB_X11_MIN_MINOR_XKB_VERSION,XKB_X11_SETUP_XKB_EXTENSION_NO_FLAGS,NULL,NULL,&h->keyEvent,NULL)&&x_keys(h);
}
static int x_key(uint32_t k){
    const int scan=1<<30;
    if(k>=XK_F1&&k<=XK_F12)return scan+58+(int)(k-XK_F1);
    if(k>=XK_F13&&k<=XK_F24)return scan+104+(int)(k-XK_F13);
    if(k>=XK_KP_1&&k<=XK_KP_9)return scan+89+(int)(k-XK_KP_1);
    switch(k){
    case XK_Left:case XK_KP_Left:return scan+80;case XK_Right:case XK_KP_Right:return scan+79;
    case XK_Up:case XK_KP_Up:return scan+82;case XK_Down:case XK_KP_Down:return scan+81;
    case XK_Home:case XK_KP_Home:return scan+74;case XK_End:case XK_KP_End:return scan+77;
    case XK_Page_Up:case XK_KP_Page_Up:return scan+75;case XK_Page_Down:case XK_KP_Page_Down:return scan+78;
    case XK_Insert:case XK_KP_Insert:return scan+73;case XK_Delete:case XK_KP_Delete:return 127;
    case XK_BackSpace:return 8;case XK_Tab:case XK_ISO_Left_Tab:return 9;
    case XK_Return:case XK_KP_Enter:return 13;case XK_Escape:return 27;
    case XK_Caps_Lock:return scan+57;case XK_Num_Lock:return scan+83;case XK_Scroll_Lock:return scan+71;
    case XK_Print:return scan+70;case XK_Pause:return scan+72;
    case XK_KP_0:return scan+98;case XK_KP_Decimal:return scan+99;
    case XK_KP_Divide:return scan+84;case XK_KP_Multiply:return scan+85;case XK_KP_Subtract:return scan+86;case XK_KP_Add:return scan+87;
    default:{
        uint32_t ch=xkb_keysym_to_utf32(xkb_keysym_to_lower(k));
        return ch>=32&&ch!=127?(int)ch:0;
    }
    }
}
static int x_shortcut(VoaHost *h,xkb_keycode_t code,const char *name){
    xkb_mod_index_t mod=xkb_keymap_mod_get_index(h->keymap,name);
    return mod!=XKB_MOD_INVALID&&xkb_state_mod_index_is_active(h->keyState,mod,XKB_STATE_MODS_EFFECTIVE)>0&&xkb_state_mod_index_is_consumed(h->keyState,code,mod)==0;
}
static void x_commit(VoaHost *h,xkb_keycode_t code,int composed){
    int n=composed?xkb_compose_state_get_utf8(h->compose,NULL,0):xkb_state_key_get_utf8(h->keyState,code,NULL,0);
    if(n<=0)return;
    // Preserve a long Compose result as a single atomic committed text event.
    if(n>1048576){h->failed=1;return;}
    VoaHostInput e={0};e.kind=4;
    char *text=n<(int)sizeof(e.text)?e.text:malloc((size_t)n+1);
    if(!text){h->failed=1;return;}
    int written=composed?xkb_compose_state_get_utf8(h->compose,text,(size_t)n+1):xkb_state_key_get_utf8(h->keyState,code,text,(size_t)n+1);
    if(written==n&&(unsigned char)text[0]>=32&&(unsigned char)text[0]!=127){
        if(h->imeForward){h->imeActive=h->imeGeneration;ime_commit(h,text,(size_t)n);}
        else if(text==e.text)enqueue(h,e);else if(!enqueue_text(h,e,text,(size_t)n))h->failed=1;
    }
    if(text!=e.text)free(text);
}
static void x_keyboard(VoaHost *h,xcb_key_press_event_t *e){
    if(!h->keyState)return;
    xkb_keycode_t code=e->detail;
    // XKB core protocol packs effective layout in bits 13-14 and real
    // modifiers in bits 0-7. Using each event's snapshot keeps queued keys
    // correct even when the current server state has already changed.
    xkb_state_update_mask(h->keyState,e->state&0xff,0,0,0,0,(e->state>>13)&3);
    xkb_keysym_t sym=xkb_state_key_get_one_sym(h->keyState,code);
    int logical=x_key(sym);
    if(logical>=32&&logical!=127&&logical<(1<<30)){
        const xkb_keysym_t *base=NULL;
        xkb_layout_index_t group=xkb_state_key_get_layout(h->keyState,code);
        if(group!=XKB_LAYOUT_INVALID&&xkb_keymap_key_get_syms_by_level(h->keymap,code,group,0,&base)==1){
            int baseKey=x_key(base[0]);if(baseKey>=32&&baseKey!=127&&baseKey<(1<<30))logical=baseKey;
        }
    }
    int shift=xkb_state_mod_name_is_active(h->keyState,XKB_MOD_NAME_SHIFT,XKB_STATE_MODS_EFFECTIVE)>0;
    int repeat=h->pressed[code]||(h->lastRelease==code&&h->releaseTime==e->time);
    h->pressed[code]=1;h->lastRelease=0;
    if(x_shortcut(h,code,XKB_MOD_NAME_CTRL)||x_shortcut(h,code,"Mod1")||x_shortcut(h,code,"Mod4")){
        xkb_compose_state_reset(h->compose);key(h,logical,shift,repeat,x_shortcut(h,code,XKB_MOD_NAME_CTRL)&&!x_shortcut(h,code,"Mod1")&&!x_shortcut(h,code,"Mod4"));return;
    }
    xkb_compose_state_feed(h->compose,sym);
    switch(xkb_compose_state_get_status(h->compose)){
    case XKB_COMPOSE_COMPOSING:return;
    case XKB_COMPOSE_COMPOSED:x_commit(h,code,1);xkb_compose_state_reset(h->compose);return;
    case XKB_COMPOSE_CANCELLED:xkb_compose_state_reset(h->compose);return;
    default:break;
    }
    key(h,logical,shift,repeat,0);
    x_commit(h,code,0);
}
#include "window_ime_x11.h"
int voa_host_key_fixture(VoaHost *h,const char *layout,const char *variant,const char *options){
    if(!h->fixture||!on_owner(h))return 0;
    if(!h->keyContext&&!x_key_context(h))return 0;
    struct xkb_rule_names names={.rules="evdev",.model="pc105",.layout=layout,.variant=variant,.options=options};
    struct xkb_keymap *map=xkb_keymap_new_from_names(h->keyContext,&names,XKB_KEYMAP_COMPILE_NO_FLAGS);
    return x_key_replace(h,map,map?xkb_state_new(map):NULL);
}
int voa_host_key_named(VoaHost *h,const char *name,unsigned state,int down,uint32_t time){
    if(!h->fixture||!on_owner(h)||!h->keymap)return 0;
    xkb_keycode_t code=xkb_keymap_key_by_name(h->keymap,name);
    if(code==XKB_KEYCODE_INVALID||code>255)return 0;
    if(down){
        xcb_key_press_event_t e={.detail=(uint8_t)code,.state=(uint16_t)state,.time=time};
        x_keyboard(h,&e);
    }else{h->pressed[code]=0;h->lastRelease=code;h->releaseTime=time;}
    return !h->failed;
}
static void x_pointer_init(VoaHost *h){
    const xcb_query_extension_reply_t *ext=xcb_get_extension_data(h->conn,&xcb_input_id);
    if(!ext||!ext->present)return;
    xcb_input_xi_query_version_reply_t *version=xcb_input_xi_query_version_reply(h->conn,xcb_input_xi_query_version(h->conn,2,2),NULL);
    if(!version)return;
    int touch=version->major_version>2||(version->major_version==2&&version->minor_version>=2);
    int pointer=version->major_version>=2;free(version);if(!pointer)return;
    struct {xcb_input_event_mask_t header;uint32_t bits;} mask={.header={XCB_INPUT_DEVICE_ALL_MASTER,1},
        .bits=XCB_INPUT_XI_EVENT_MASK_BUTTON_PRESS|XCB_INPUT_XI_EVENT_MASK_BUTTON_RELEASE|XCB_INPUT_XI_EVENT_MASK_MOTION};
    if(touch)mask.bits|=XCB_INPUT_XI_EVENT_MASK_TOUCH_BEGIN|XCB_INPUT_XI_EVENT_MASK_TOUCH_UPDATE|XCB_INPUT_XI_EVENT_MASK_TOUCH_END;
    if(checked(h->conn,xcb_input_xi_select_events_checked(h->conn,h->window,1,&mask.header))){h->xiOpcode=ext->major_opcode;h->xiTouch=touch;}
}
static void x_pointer_event(VoaHost *h,xcb_ge_generic_event_t *ge){
    if(ge->extension!=h->xiOpcode||!h->xiOpcode)return;
    switch(ge->event_type){
    case XCB_INPUT_TOUCH_BEGIN:case XCB_INPUT_TOUCH_UPDATE:case XCB_INPUT_TOUCH_END:{
        xcb_input_touch_begin_event_t *e=(void*)ge;
        uint64_t id=((uint64_t)e->sourceid<<32)|e->detail;
        pointer_event(h,ge->event_type==XCB_INPUT_TOUCH_BEGIN?7:ge->event_type==XCB_INPUT_TOUCH_END?2:6,VOA_TOUCH,id,e->event_x/65536.0,e->event_y/65536.0);break;
    }
    case XCB_INPUT_BUTTON_PRESS:case XCB_INPUT_BUTTON_RELEASE:case XCB_INPUT_MOTION:{
        xcb_input_button_press_event_t *e=(void*)ge;
        double x=e->event_x/65536.0,y=e->event_y/65536.0;
        if(ge->event_type==XCB_INPUT_BUTTON_PRESS&&(e->detail==4||e->detail==5)){wheel(h,x,y,e->detail==4?-64:64);break;}
        // XI2 direct touch is delivered explicitly; suppress the duplicate
        // emulated pointer click/motion, while retaining emulated scroll.
        if(h->xiTouch&&(e->flags&XCB_INPUT_POINTER_EVENT_FLAGS_POINTER_EMULATED))break;
        if(ge->event_type==XCB_INPUT_MOTION)pointer_event(h,6,VOA_MOUSE,e->deviceid,x,y);
        else if(e->detail==1)pointer_event(h,ge->event_type==XCB_INPUT_BUTTON_PRESS?7:2,VOA_MOUSE,e->deviceid,x,y);
        break;
    }
    }
}
VoaHost *voa_host_open(const char *title,int w,int height){
    VoaHost *h=calloc(1,sizeof(*h));if(!h)return NULL;
    record_owner(h);h->w=w;h->h=height;h->scale=1;h->dirty=1;
    if(!init_wake(h))goto fail;
    int screen=0;h->conn=xcb_connect(NULL,&screen);
    if(!h->conn||xcb_connection_has_error(h->conn))goto fail;
    xcb_screen_iterator_t s=xcb_setup_roots_iterator(xcb_get_setup(h->conn));
    for(int i=0;i<screen&&s.rem;i++)xcb_screen_next(&s);
    if(!s.rem)goto fail;
    h->root=s.data->root;x_scale(h);if(!x_key_init(h))goto fail;
    const xcb_query_extension_reply_t *randr=xcb_get_extension_data(h->conn,&xcb_randr_id);
    if(randr&&randr->present){
        xcb_randr_query_version_reply_t *v=xcb_randr_query_version_reply(h->conn,xcb_randr_query_version(h->conn,1,3),NULL);
        if(v&&(v->major_version>1||(v->major_version==1&&v->minor_version>=3))){
            if(checked(h->conn,xcb_randr_select_input_checked(h->conn,h->root,XCB_RANDR_NOTIFY_MASK_SCREEN_CHANGE|XCB_RANDR_NOTIFY_MASK_CRTC_CHANGE|XCB_RANDR_NOTIFY_MASK_OUTPUT_CHANGE)))h->randrEvent=randr->first_event;
        }
        free(v);
    }
    h->w=(int)lround(w*h->scale);h->h=(int)lround(height*h->scale);
    if(h->w<1||h->h<1||h->w>16384||h->h>16384)goto fail;
    xcb_window_t window=xcb_generate_id(h->conn);
    uint32_t mask=XCB_EVENT_MASK_EXPOSURE|XCB_EVENT_MASK_STRUCTURE_NOTIFY|XCB_EVENT_MASK_FOCUS_CHANGE|XCB_EVENT_MASK_POINTER_MOTION|XCB_EVENT_MASK_BUTTON_PRESS|XCB_EVENT_MASK_BUTTON_RELEASE|XCB_EVENT_MASK_KEY_PRESS|XCB_EVENT_MASK_KEY_RELEASE|XCB_EVENT_MASK_PROPERTY_CHANGE;
    if(!checked(h->conn,xcb_create_window_checked(h->conn,XCB_COPY_FROM_PARENT,window,h->root,0,0,h->w,h->h,0,XCB_WINDOW_CLASS_INPUT_OUTPUT,s.data->root_visual,XCB_CW_EVENT_MASK,&mask)))goto fail;
    h->window=window;x_pointer_init(h);x_clipboard_init(h);x_drop_init(h);x_ime_init(h,screen);
    h->protocols=atom(h,"WM_PROTOCOLS");h->deleteWindow=atom(h,"WM_DELETE_WINDOW");
    if(!h->protocols||!h->deleteWindow||!checked(h->conn,xcb_change_property_checked(h->conn,XCB_PROP_MODE_REPLACE,window,h->protocols,XCB_ATOM_ATOM,32,1,&h->deleteWindow)))goto fail;
    xcb_atom_t netName=atom(h,"_NET_WM_NAME"),utf8=atom(h,"UTF8_STRING");
    xcb_change_property(h->conn,XCB_PROP_MODE_REPLACE,window,XCB_ATOM_WM_NAME,XCB_ATOM_STRING,8,strlen(title),title);
    if(netName&&utf8)xcb_change_property(h->conn,XCB_PROP_MODE_REPLACE,window,netName,utf8,8,strlen(title),title);
    // Notify on desktop resource changes without selecting any input on root.
    uint32_t property=XCB_EVENT_MASK_PROPERTY_CHANGE;
    xcb_change_window_attributes(h->conn,h->root,XCB_CW_EVENT_MASK,&property);
    if(!checked(h->conn,xcb_map_window_checked(h->conn,window)))goto fail;
    return h;
fail:voa_host_close(h);return NULL;
}
void voa_host_close(VoaHost *h){
    if(!h)return;
    x_ime_close(h);x_drop_clear(h,1);x_clipboard_close(h);free(h->clipboardText);
    if(h->conn){if(h->cursor)xcb_free_cursor(h->conn,h->cursor);if(h->window)xcb_destroy_window(h->conn,h->window);xcb_flush(h->conn);xcb_disconnect(h->conn);}
    x_key_close(h);
    for(int i=0;i<2;i++)if(h->pipefd[i]>=0)close(h->pipefd[i]);
    for(size_t i=0;i<h->count;i++)free(h->queue[(h->head+i)%h->capacity].payload);
    free(h->queue);free(h);
}
const char *voa_host_name(VoaHost *h){return h->fixture?"fixture":"x11";}
VoaCPUSurface *voa_host_surface(VoaHost *h){return voa_cpu_open_handle((uintptr_t)h->window,NULL);}
// Pick the active CRTC with the largest intersection with this window.
// RandR's pixel clock and mode totals yield the refresh frequency; invalid
// or absent timing data leaves the render pacer's standard fallback intact.
int voa_host_refresh(VoaHost *h){
    if(h->fixture||!h->randrEvent||h->closing)return 0;
    xcb_translate_coordinates_cookie_t tc=xcb_translate_coordinates(h->conn,h->window,h->root,0,0);
    xcb_randr_get_screen_resources_current_cookie_t rc=xcb_randr_get_screen_resources_current(h->conn,h->root);
    xcb_translate_coordinates_reply_t *pos=xcb_translate_coordinates_reply(h->conn,tc,NULL);
    xcb_randr_get_screen_resources_current_reply_t *r=xcb_randr_get_screen_resources_current_reply(h->conn,rc,NULL);
    int rate=0;int64_t best=-1;
    if(pos&&r){
        xcb_randr_crtc_t *crtcs=xcb_randr_get_screen_resources_current_crtcs(r);
        xcb_randr_mode_info_t *modes=xcb_randr_get_screen_resources_current_modes(r);
        for(int i=0;i<xcb_randr_get_screen_resources_current_crtcs_length(r);i++){
            xcb_randr_get_crtc_info_reply_t *c=xcb_randr_get_crtc_info_reply(h->conn,xcb_randr_get_crtc_info(h->conn,crtcs[i],r->config_timestamp),NULL);
            if(c&&c->mode&&c->width&&c->height){
                int left=pos->dst_x>c->x?pos->dst_x:c->x;
                int top=pos->dst_y>c->y?pos->dst_y:c->y;
                int right=pos->dst_x+h->w<c->x+c->width?pos->dst_x+h->w:c->x+c->width;
                int bottom=pos->dst_y+h->h<c->y+c->height?pos->dst_y+h->h:c->y+c->height;
                int64_t area=right>left&&bottom>top?(int64_t)(right-left)*(bottom-top):0;
                if(area>best){
                    for(int j=0;j<xcb_randr_get_screen_resources_current_modes_length(r);j++){
                        xcb_randr_mode_info_t m=modes[j];
                        if(m.id==c->mode&&m.dot_clock&&m.htotal&&m.vtotal){
                            double hz=(double)m.dot_clock/m.htotal/m.vtotal;
                            if(m.mode_flags&XCB_RANDR_MODE_FLAG_INTERLACE)hz*=2;
                            if(m.mode_flags&XCB_RANDR_MODE_FLAG_DOUBLE_SCAN)hz/=2;
                            if(hz>=10&&hz<=1000){rate=(int)lround(hz);best=area;}
                            break;
                        }
                    }
                }
            }
            free(c);
        }
    }
    free(pos);free(r);return rate;
}
int voa_host_resize(VoaHost *h,int w,int height){
    if(h->fixture){size_changed(h,w,height);return 1;}
    if(w<1||height<1||w>16384||height>16384)return 0;
    uint32_t v[]={w,height};return checked(h->conn,xcb_configure_window_checked(h->conn,h->window,XCB_CONFIG_WINDOW_WIDTH|XCB_CONFIG_WINDOW_HEIGHT,v));
}
int voa_host_wake(VoaHost *h){
    char b=1;ssize_t n;do{n=write(h->pipefd[1],&b,1);}while(n<0&&errno==EINTR);
    return n==1||(n<0&&(errno==EAGAIN||errno==EWOULDBLOCK));
}
static void poll_wake(VoaHost *h){
    char b[128];ssize_t n;
    do{n=read(h->pipefd[0],b,sizeof(b));if(n>0)h->woken=1;}while(n>0||(n<0&&errno==EINTR));
}
static void wait_native(VoaHost *h,int timeout){
    struct pollfd p[2]={{h->pipefd[0],POLLIN,0},{h->fixture?-1:xcb_get_file_descriptor(h->conn),POLLIN,0}};
    int n=poll(p,2,timeout);
    if(n<0&&errno!=EINTR)h->failed=1;
    if(p[0].revents&(POLLERR|POLLHUP|POLLNVAL)||p[1].revents&(POLLERR|POLLHUP|POLLNVAL))h->failed=1;
}
int voa_host_pump(VoaHost *h){
    if(h->fixture)return !h->failed;
    h->budget=0;int i=0;
    for(;i<256;i++){
        xcb_generic_event_t *ev=xcb_poll_for_event(h->conn);if(!ev)break;
        uint8_t type=ev->response_type&0x7f;
        if(h->xim&&xcb_xim_filter_event(h->xim,ev)){free(ev);continue;}
        if(h->randrEvent&&(type==h->randrEvent+XCB_RANDR_SCREEN_CHANGE_NOTIFY||type==h->randrEvent+XCB_RANDR_NOTIFY)){expose(h);free(ev);continue;}
        if(h->keyEvent&&type==h->keyEvent){
            uint8_t kind=((uint8_t*)ev)[1];
            if((kind==XCB_XKB_NEW_KEYBOARD_NOTIFY||kind==XCB_XKB_MAP_NOTIFY)&&!x_keys(h))h->failed=1;
            free(ev);if(h->failed)break;continue;
        }
        switch(type){
        case XCB_EXPOSE:expose(h);break;
        case XCB_CONFIGURE_NOTIFY:{xcb_configure_notify_event_t *e=(void*)ev;size_changed(h,e->width,e->height);break;}
        case XCB_MAP_NOTIFY:h->suspended=0;expose(h);break;
        case XCB_UNMAP_NOTIFY:h->suspended=1;x_ime_blur(h);cancel_contacts(h);break;
        case XCB_DESTROY_NOTIFY:h->closing=1;h->window=0;break;
        case XCB_CLIENT_MESSAGE:{xcb_client_message_event_t *e=(void*)ev;if(e->type==h->protocols&&e->format==32&&e->data.data32[0]==h->deleteWindow)h->closing=1;else x_drop_message(h,e);break;}
        case XCB_SELECTION_REQUEST:x_clipboard_serve(h,(void*)ev);break;
        case XCB_SELECTION_NOTIFY:x_clipboard_notify(h,(void*)ev);x_drop_notify(h,(void*)ev);break;
        case XCB_SELECTION_CLEAR:x_clipboard_lost(h,(void*)ev);break;
        case XCB_PROPERTY_NOTIFY:{xcb_property_notify_event_t *e=(void*)ev;x_clipboard_property(h,e);x_drop_property(h,e);if(e->window==h->root&&e->atom==XCB_ATOM_RESOURCE_MANAGER){x_scale(h);expose(h);}break;}
        case XCB_MAPPING_NOTIFY:if(!x_keys(h))h->failed=1;break;
        case XCB_GE_GENERIC:x_pointer_event(h,(void*)ev);break;
        case XCB_MOTION_NOTIFY:{xcb_motion_notify_event_t *e=(void*)ev;if(!h->xiOpcode)pointer_event(h,6,VOA_MOUSE,1,e->event_x,e->event_y);break;}
        case XCB_BUTTON_PRESS:case XCB_BUTTON_RELEASE:{
            xcb_button_press_event_t *e=(void*)ev;int down=(ev->response_type&0x7f)==XCB_BUTTON_PRESS;
            if(h->xiOpcode)break;
            if(e->detail==1)pointer_event(h,down?7:2,VOA_MOUSE,1,e->event_x,e->event_y);
            else if(down&&(e->detail==4||e->detail==5))wheel(h,e->event_x,e->event_y,e->detail==4?-64:64);
            break;
        }
        case XCB_FOCUS_IN:{xcb_focus_in_event_t *e=(void*)ev;if(e->mode==XCB_NOTIFY_MODE_NORMAL){h->ximFocused=1;x_ime_reconcile(h);}break;}
        case XCB_FOCUS_OUT:{xcb_focus_out_event_t *e=(void*)ev;if(e->mode==XCB_NOTIFY_MODE_NORMAL){x_ime_blur(h);x_key_reset(h);cancel_contacts(h);input(h,8,0,0);if(h->clipboardRequest)x_clipboard_finish(h,0,NULL,0);}break;}
        case XCB_KEY_RELEASE:case XCB_KEY_PRESS:x_ime_key(h,(void*)ev);break;
        }
        free(ev);if(h->closing||h->failed)break;
    }
    h->budget=i==256;x_clipboard_tick(h);x_drop_tick(h);x_ime_tick(h);
    if(xcb_connection_has_error(h->conn))h->failed=1;
    return !h->failed;
}
#endif

VoaHost *voa_host_fixture(int w,int height){
    VoaHost *h=calloc(1,sizeof(*h));if(!h)return NULL;
    h->fixture=1;record_owner(h);h->w=w;h->h=height;h->scale=1;h->dirty=1;
    if(!init_wake(h)){voa_host_close(h);return NULL;}return h;
}
int voa_host_metrics(VoaHost *h,int *w,int *height,double *scale){
    if(h->closing||h->failed||h->suspended)return 0;
#ifdef _WIN32
    if(!h->fixture){if(IsIconic(h->hwnd))return 0;win_metrics(h);}
#else
    if(!h->fixture){
        xcb_get_geometry_reply_t *g=xcb_get_geometry_reply(h->conn,xcb_get_geometry(h->conn,h->window),NULL);
        if(!g)return 0;
        h->w=g->width;h->h=g->height;free(g);
    }
#endif
    *w=h->w;*height=h->h;*scale=h->scale;return h->w>0&&h->h>0;
}
int voa_host_poll(VoaHost *h,int timeout,int latest,VoaHostInput *out){
    memset(out,0,sizeof(*out));
    if(!voa_host_pump(h))return -1;
    poll_wake(h);
    if(h->closing)return 1;
    if(h->woken){h->woken=0;return 9;}
    int kind=dequeue(h,latest,out);
    if(kind||h->budget||(h->dirty&&!h->suspended)||!timeout)return kind?kind:((h->budget||(h->dirty&&!h->suspended))?3:0);
    if(h->clipboardRequest&&timeout>20)timeout=20;
#ifndef _WIN32
    if((h->xdReader||h->xdAwaitSerial)&&timeout>20)timeout=20;
#endif
    wait_native(h,timeout);
    if(!voa_host_pump(h))return -1;
    poll_wake(h);
    if(h->closing)return 1;
    if(h->woken){h->woken=0;return 9;}
    kind=dequeue(h,latest,out);return kind?kind:((h->budget||(h->dirty&&!h->suspended))?3:0);
}

// Test-only access to the same decoding primitives, not synthetic OS events.
int voa_host_utf16_fixture(VoaHost *h,uint16_t unit){
    if(!h->fixture||!on_owner(h))return 0;
    utf16(h,unit);return !h->failed;
}
int voa_host_key_reset_fixture(VoaHost *h){
    if(!h->fixture||!on_owner(h))return 0;
    h->surrogate=0;
#ifndef _WIN32
    x_key_reset(h);
#endif
    input(h,8,0,0);return !h->failed;
}

int voa_host_cursor(VoaHost *h,int shape){
    if(!on_owner(h)||h->closing||h->failed||shape<0||shape>11)return 0;
    if(shape==h->cursorShape)return 1;
    if(h->fixture){h->cursorShape=shape;return 1;}
#ifdef _WIN32
    static const int ids[]={32512,32513,32514,32515,32650,32642,32643,32644,32645,32646,32648,32649};
    HCURSOR next=LoadCursorW(NULL,MAKEINTRESOURCEW(ids[shape]));
    if(!next)return 0;
    h->cursor=next;SetCursor(next); // Shared system resource; never destroy it.
#else
    // X core cursor font is available independent of the user's X theme.
    static const uint16_t glyphs[]={XC_left_ptr,XC_xterm,XC_watch,XC_crosshair,XC_watch,XC_top_left_corner,XC_top_right_corner,XC_sb_h_double_arrow,XC_sb_v_double_arrow,XC_fleur,XC_X_cursor,XC_hand2};
    xcb_font_t font=xcb_generate_id(h->conn);
    if(!checked(h->conn,xcb_open_font_checked(h->conn,font,6,"cursor")))return 0;
    xcb_cursor_t next=xcb_generate_id(h->conn);
    uint16_t glyph=glyphs[shape];
    int ok=checked(h->conn,xcb_create_glyph_cursor_checked(h->conn,next,font,font,glyph,glyph+1,0,0,0,65535,65535,65535));
    xcb_close_font(h->conn,font);if(!ok)return 0;
    uint32_t v=next;
    if(!checked(h->conn,xcb_change_window_attributes_checked(h->conn,h->window,XCB_CW_CURSOR,&v))){
        xcb_free_cursor(h->conn,next);return 0;
    }
    if(h->cursor)xcb_free_cursor(h->conn,h->cursor);
    h->cursor=next;xcb_flush(h->conn);
#endif
    h->cursorShape=shape;return 1;
}
int voa_host_cursor_shape(VoaHost *h){return h->cursorShape;}

int voa_host_clipboard(VoaHost *h,uint64_t id,int write,const char *text,size_t size){
    if(!on_owner(h)||h->closing||h->failed||!id||size>1048576||(!text&&size)||(size&&memchr(text,0,size)))return 0;
    if(h->fixture){
        if(write){char *p=malloc(size+1);if(!p)return 0;if(size)memcpy(p,text,size);p[size]=0;
            free(h->clipboardText);h->clipboardText=p;h->clipboardSize=size;}
        clipboard_result(h,id,h->clipboardText!=NULL,write?NULL:h->clipboardText,write?0:h->clipboardSize);return !h->failed;
    }
#ifdef _WIN32
    if(h->clipboardRequest)clipboard_done(h,0,NULL,0);
    h->clipboardRequest=id;h->clipboardDeadline=clipboard_now()+750;h->clipboardWrite=write;
    if(write&&size){h->clipboardPending=malloc(size);if(!h->clipboardPending){clipboard_done(h,0,NULL,0);return 1;}memcpy(h->clipboardPending,text,size);h->clipboardPendingSize=size;}
    return 1;
#else
    return x_clipboard_start(h,id,write,text,size);
#endif
}

int voa_host_drop_ack(VoaHost *h,uint64_t serial,int accepted){
    if(!on_owner(h)||!serial)return 0;
#ifdef _WIN32
    (void)accepted;return 1; // COM COPY result was already returned to the source.
#else
    if(h->fixture)return 1;
    if(h->xdAwaitSerial!=serial)return 0;
    x_drop_send(h,h->xdFinished,accepted?1:0,accepted?h->xdCopy:0);x_drop_clear(h,0);return 1;
#endif
}
