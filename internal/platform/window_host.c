//go:build linux || (windows && amd64)

#include "window_host.h"
#include <stdlib.h>
#include <string.h>
#include <stdio.h>
#include <math.h>
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <windowsx.h>
#else
#include <xcb/xcb.h>
#include <xcb/randr.h>
#include <X11/keysym.h>
#include <unistd.h>
#include <fcntl.h>
#include <poll.h>
#include <errno.h>
#include <limits.h>
#include <pthread.h>
#endif

extern void voaLiveFrame(uintptr_t handle);

struct VoaHost {
    int w,h,dirty,closing,failed,fixture,armed,running,woken,suspended,budget;
    double scale;
    uintptr_t live;
    VoaHostInput *queue;
    size_t capacity,head,count;
#ifdef _WIN32
    DWORD owner;
    HWND hwnd;
    HINSTANCE instance;
    DPI_AWARENESS_CONTEXT previousDPI;
    int modal,registered,captured;
    WCHAR className[64];
    WCHAR surrogate;
    HANDLE wakeEvent;
#else
    pthread_t owner;
    xcb_connection_t *conn;
    xcb_window_t window,root;
    xcb_atom_t protocols,deleteWindow;
    int pipefd[2];
    xcb_get_keyboard_mapping_reply_t *keys;
    uint8_t minKey,maxKey,lastRelease,pressed[256],randrEvent;
    uint32_t releaseTime;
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

// The owner collects input into a FIFO even while the application is blocked.
// Only adjacent motion is eligible for coalescing, at the consumer boundary.
// Overflow fails closed rather than silently dropping a key or release.
static int enqueue(VoaHost *h,VoaHostInput e) {
    if(h->closing||h->failed)return 0;
    if(h->count==h->capacity){
        size_t cap=h->capacity?h->capacity*2:64;
        if(cap>65536){h->failed=1;return 0;}
        VoaHostInput *q=malloc(cap*sizeof(*q));
        if(!q){h->failed=1;return 0;}
        for(size_t i=0;i<h->count;i++)q[i]=h->queue[(h->head+i)%h->capacity];
        free(h->queue);h->queue=q;h->capacity=cap;h->head=0;
    }
    h->queue[(h->head+h->count)%h->capacity]=e;h->count++;
    return 1;
}
static int dequeue(VoaHost *h,int latest,VoaHostInput *out){
    if(!h->count)return 0;
    do{
        *out=h->queue[h->head];
        h->head=(h->head+1)%h->capacity;h->count--;
    }while(latest&&out->kind==6&&h->count&&h->queue[h->head].kind==6);
    return out->kind;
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
static void key(VoaHost *h,int code,int shift,int repeat){
    if(!code)return;
    VoaHostInput e={0};e.kind=5;e.key=code;e.shift=shift;e.repeat=repeat;enqueue(h,e);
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
static void wheel(VoaHost *h,int x,int y,double delta){
    VoaHostInput e={0};e.kind=10;e.x=x;e.y=y;e.wheel=delta;enqueue(h,e);
}
int voa_host_changed(VoaHost *h,int consume){int d=h->dirty;if(consume)h->dirty=0;return d;}
int voa_host_closing(VoaHost *h){return h->closing;}
int voa_host_suspended(VoaHost *h){return h->suspended;}
void voa_host_suspend_fixture(VoaHost *h,int suspended){if(h->fixture){h->suspended=suspended;if(!suspended)expose(h);}}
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

static int win_key(WPARAM k){
    switch(k){
    case VK_LEFT:return 1073741904;case VK_RIGHT:return 1073741903;
    case VK_UP:return 1073741906;case VK_DOWN:return 1073741905;
    case VK_HOME:return 1073741898;case VK_END:return 1073741901;
    case VK_PRIOR:return 1073741899;case VK_NEXT:return 1073741902;
    case VK_DELETE:return 127;
    case VK_RETURN:case VK_TAB:case VK_SPACE:case VK_BACK:case VK_ESCAPE:return (int)k;
    default:if(k>='A'&&k<='Z')return (int)(k-'A'+'a');if(k>='0'&&k<='9')return (int)k;return 0;
    }
}
static void win_metrics(VoaHost *h){
    RECT rc;
    if(!IsIconic(h->hwnd)&&GetClientRect(h->hwnd,&rc)&&rc.right>0&&rc.bottom>0){h->w=rc.right;h->h=rc.bottom;}
    UINT dpi=GetDpiForWindow(h->hwnd);h->scale=dpi?dpi/96.0:1;
}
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
    case WM_ERASEBKGND:return 1; // Voa owns every client pixel.
    case WM_PAINT:{
        PAINTSTRUCT ps;BeginPaint(hwnd,&ps);EndPaint(hwnd,&ps);
        if(!IsIconic(hwnd))expose(h);
        return 0;
    }
    case WM_SIZE:
        h->suspended=wp==SIZE_MINIMIZED;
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
    case WM_MOUSEMOVE:input(h,6,GET_X_LPARAM(lp),GET_Y_LPARAM(lp));return 0;
    case WM_LBUTTONDOWN:SetCapture(hwnd);h->captured=1;input(h,7,GET_X_LPARAM(lp),GET_Y_LPARAM(lp));return 0;
    case WM_LBUTTONUP:h->captured=0;input(h,2,GET_X_LPARAM(lp),GET_Y_LPARAM(lp));if(GetCapture()==hwnd)ReleaseCapture();return 0;
    case WM_KILLFOCUS:h->surrogate=0;input(h,8,0,0);return 0;
    case WM_CANCELMODE:h->captured=0;if(GetCapture()==hwnd)ReleaseCapture();input(h,8,0,0);return 0;
    case WM_CAPTURECHANGED:if(h->captured){h->captured=0;input(h,8,0,0);}return 0;
    case WM_MOUSEWHEEL:{
        POINT p={GET_X_LPARAM(lp),GET_Y_LPARAM(lp)};ScreenToClient(hwnd,&p);
        wheel(h,p.x,p.y,-64.0*GET_WHEEL_DELTA_WPARAM(wp)/WHEEL_DELTA);return 0;
    }
    case WM_KEYDOWN:key(h,win_key(wp),(GetKeyState(VK_SHIFT)&0x8000)!=0,(lp&(1L<<30))!=0);return 0;
    case WM_CHAR:{
        uint32_t v=(uint32_t)wp;
        if(v>=0xd800&&v<=0xdbff){h->surrogate=(WCHAR)v;return 0;}
        if(v>=0xdc00&&v<=0xdfff&&h->surrogate)v=0x10000+((h->surrogate-0xd800)<<10)+(v-0xdc00);
        h->surrogate=0;unicode(h,v);return 0;
    }
    }
    return DefWindowProcW(hwnd,msg,wp,lp);
}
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
    ShowWindow(hwnd,SW_SHOW);win_metrics(h);
    // Actual startup monitor can differ from system DPI.
    if(!voa_host_resize(h,(int)lround(w*h->scale),(int)lround(height*h->scale)))goto fail;
    return h;
fail:voa_host_close(h);return NULL;
}
void voa_host_close(VoaHost *h){
    if(!h)return;
    if(h->hwnd){KillTimer(h->hwnd,1);DestroyWindow(h->hwnd);}
    if(h->registered)UnregisterClassW(h->className,h->instance);
    if(h->previousDPI)SetThreadDpiAwarenessContext(h->previousDPI);
    if(h->wakeEvent)CloseHandle(h->wakeEvent);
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
    h->budget=i==256;return !h->failed;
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
static void x_keys(VoaHost *h){
    free(h->keys);h->keys=NULL;
    const xcb_setup_t *s=xcb_get_setup(h->conn);h->minKey=s->min_keycode;h->maxKey=s->max_keycode;
    h->keys=xcb_get_keyboard_mapping_reply(h->conn,xcb_get_keyboard_mapping(h->conn,h->minKey,h->maxKey-h->minKey+1),NULL);
}
static int x_key(uint32_t k){
    switch(k){
    case XK_Left:return 1073741904;case XK_Right:return 1073741903;
    case XK_Up:return 1073741906;case XK_Down:return 1073741905;
    case XK_Home:return 1073741898;case XK_End:return 1073741901;
    case XK_Page_Up:return 1073741899;case XK_Page_Down:return 1073741902;
    case XK_Delete:return 127;case XK_BackSpace:return 8;case XK_Tab:case XK_ISO_Left_Tab:return 9;
    case XK_Return:case XK_KP_Enter:return 13;case XK_Escape:return 27;
    default:if(k>=32&&k<127)return (int)(k>='A'&&k<='Z'?k+32:k);return 0;
    }
}
static void x_keyboard(VoaHost *h,xcb_key_press_event_t *e){
    if(!h->keys||e->detail<h->minKey||e->detail>h->maxKey||!h->keys->keysyms_per_keycode)return;
    xcb_keysym_t *sym=xcb_get_keyboard_mapping_keysyms(h->keys)+(e->detail-h->minKey)*h->keys->keysyms_per_keycode;
    int shift=(e->state&XCB_MOD_MASK_SHIFT)!=0;uint32_t base=sym[0],v=base;
    if(shift&&h->keys->keysyms_per_keycode>1&&sym[1])v=sym[1];
    if((e->state&XCB_MOD_MASK_LOCK)&&v>='a'&&v<='z')v-=32;
    else if((e->state&XCB_MOD_MASK_LOCK)&&v>='A'&&v<='Z')v+=32;
    int repeat=h->pressed[e->detail]||(h->lastRelease==e->detail&&h->releaseTime==e->time);
    h->pressed[e->detail]=1;h->lastRelease=0;
    key(h,x_key(base),shift,repeat);
    if(!(e->state&(XCB_MOD_MASK_CONTROL|XCB_MOD_MASK_1))){
        if(v<=0xff)unicode(h,v);
        else if((v&0xff000000)==0x01000000)unicode(h,v&0xffffff);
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
    h->root=s.data->root;x_scale(h);x_keys(h);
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
    uint32_t mask=XCB_EVENT_MASK_EXPOSURE|XCB_EVENT_MASK_STRUCTURE_NOTIFY|XCB_EVENT_MASK_FOCUS_CHANGE|XCB_EVENT_MASK_POINTER_MOTION|XCB_EVENT_MASK_BUTTON_PRESS|XCB_EVENT_MASK_BUTTON_RELEASE|XCB_EVENT_MASK_KEY_PRESS|XCB_EVENT_MASK_KEY_RELEASE;
    if(!checked(h->conn,xcb_create_window_checked(h->conn,XCB_COPY_FROM_PARENT,window,h->root,0,0,h->w,h->h,0,XCB_WINDOW_CLASS_INPUT_OUTPUT,s.data->root_visual,XCB_CW_EVENT_MASK,&mask)))goto fail;
    h->window=window;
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
    if(h->conn){if(h->window)xcb_destroy_window(h->conn,h->window);xcb_flush(h->conn);xcb_disconnect(h->conn);}
    free(h->keys);
    for(int i=0;i<2;i++)if(h->pipefd[i]>=0)close(h->pipefd[i]);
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
        if(h->randrEvent&&(type==h->randrEvent+XCB_RANDR_SCREEN_CHANGE_NOTIFY||type==h->randrEvent+XCB_RANDR_NOTIFY)){expose(h);free(ev);continue;}
        switch(type){
        case XCB_EXPOSE:expose(h);break;
        case XCB_CONFIGURE_NOTIFY:{xcb_configure_notify_event_t *e=(void*)ev;size_changed(h,e->width,e->height);break;}
        case XCB_MAP_NOTIFY:h->suspended=0;expose(h);break;
        case XCB_UNMAP_NOTIFY:h->suspended=1;break;
        case XCB_DESTROY_NOTIFY:h->closing=1;h->window=0;break;
        case XCB_CLIENT_MESSAGE:{xcb_client_message_event_t *e=(void*)ev;if(e->type==h->protocols&&e->format==32&&e->data.data32[0]==h->deleteWindow)h->closing=1;break;}
        case XCB_PROPERTY_NOTIFY:{xcb_property_notify_event_t *e=(void*)ev;if(e->window==h->root&&e->atom==XCB_ATOM_RESOURCE_MANAGER){x_scale(h);expose(h);}break;}
        case XCB_MAPPING_NOTIFY:x_keys(h);break;
        case XCB_MOTION_NOTIFY:{xcb_motion_notify_event_t *e=(void*)ev;input(h,6,e->event_x,e->event_y);break;}
        case XCB_BUTTON_PRESS:case XCB_BUTTON_RELEASE:{
            xcb_button_press_event_t *e=(void*)ev;int down=(ev->response_type&0x7f)==XCB_BUTTON_PRESS;
            if(e->detail==1)input(h,down?7:2,e->event_x,e->event_y);
            else if(down&&(e->detail==4||e->detail==5))wheel(h,e->event_x,e->event_y,e->detail==4?-64:64);
            break;
        }
        case XCB_FOCUS_OUT:{xcb_focus_out_event_t *e=(void*)ev;if(e->mode==XCB_NOTIFY_MODE_NORMAL){memset(h->pressed,0,sizeof(h->pressed));h->lastRelease=0;input(h,8,0,0);}break;}
        case XCB_KEY_RELEASE:{xcb_key_release_event_t *e=(void*)ev;h->pressed[e->detail]=0;h->lastRelease=e->detail;h->releaseTime=e->time;break;}
        case XCB_KEY_PRESS:x_keyboard(h,(void*)ev);break;
        }
        free(ev);if(h->closing||h->failed)break;
    }
    h->budget=i==256;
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
    wait_native(h,timeout);
    if(!voa_host_pump(h))return -1;
    poll_wake(h);
    if(h->closing)return 1;
    if(h->woken){h->woken=0;return 9;}
    kind=dequeue(h,latest,out);return kind?kind:((h->budget||(h->dirty&&!h->suspended))?3:0);
}
