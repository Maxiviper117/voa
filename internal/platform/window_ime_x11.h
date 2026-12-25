// XIM uses the existing XCB event connection, never a second event owner.
// Prefer server-owned OverTheSpot (Fcitx default), then Root. Do not pretend
// a callback-only server can render an inline preedit without an implementation.
static uint32_t x_ime_style(const uint8_t *data,size_t size){
    if(!data||size<4)return 0;
    uint16_t count;memcpy(&count,data,2);
    if(count>256||(size_t)count*4>size-4)return 0;
    static const uint32_t preference[]={
        XCB_IM_PreeditPosition|XCB_IM_StatusNothing,
        XCB_IM_PreeditPosition|XCB_IM_StatusNone,
        XCB_IM_PreeditNothing|XCB_IM_StatusNothing,
        XCB_IM_PreeditNothing|XCB_IM_StatusNone,
        XCB_IM_PreeditNone|XCB_IM_StatusNone
    };
    for(size_t p=0;p<sizeof(preference)/sizeof(preference[0]);p++)
        for(uint16_t i=0;i<count;i++){uint32_t style;memcpy(&style,data+4+i*4,4);if(style==preference[p])return style;}
    return 0;
}
uint32_t voa_host_ime_style_fixture(const uint8_t *data,size_t size){return x_ime_style(data,size);}
static void x_ime_reconcile(VoaHost*);
static void x_ime_send_next(VoaHost*);
static void x_ime_destroyed(xcb_xim_t *im,xcb_xic_t ic,void *user){(void)im;(void)ic;(void)user;}
static int x_ime_current(VoaHost*,xcb_xic_t);
static void x_ime_positioned(xcb_xim_t *im,xcb_xic_t ic,void *user){
    (void)im;VoaHost *h=user;
    if(x_ime_current(h,ic)){h->ximPlacePending=0;if(h->ximPlaceDirty)native_ime_place(h);}
}
static void x_ime_retire(VoaHost *h){
    xcb_xic_t old=h->xic;
    h->xic=0;h->ximGeneration=0;h->imeActive=0;h->ximWaiting=0;h->ximPlacePending=0;h->ximPlaceDirty=0;
    if(old&&h->xim&&h->ximConnected){
        xcb_xim_unset_ic_focus(h->xim,old);
        xcb_xim_destroy_ic(h->xim,old,x_ime_destroyed,h);
    }
}
static int x_ime_current(VoaHost *h,xcb_xic_t ic){
    return !h->ximClosing&&!h->suspended&&h->window&&h->ximFocused&&h->xic&&ic==h->xic&&h->ximGeneration==h->imeGeneration&&h->imeGeneration;
}
static void x_ime_local(VoaHost *h,xcb_key_press_event_t *event){
    if((event->response_type&0x7f)==XCB_KEY_PRESS)x_keyboard(h,event);
    else{h->pressed[event->detail]=0;h->lastRelease=event->detail;h->releaseTime=event->time;}
}
static void x_ime_fallback(VoaHost *h){
    h->imeForward=1;for(size_t i=0;i<h->ximKeyCount;i++)x_ime_local(h,&h->ximKeys[i]);h->imeForward=0;
    h->ximKeyCount=0;
}
static void native_ime_place(VoaHost *h){
    if(!x_ime_current(h,h->xic)||!(h->ximStyle&XCB_IM_PreeditPosition))return;
    xcb_point_t spot={(int16_t)h->imeX,(int16_t)(h->imeY+h->imeH)};
    if(xcb_xim_support_extension(h->xim,XCB_XIM_EXTENSION,XCB_XIM_EXT_MOVE))
        xcb_xim_ext_move(h->xim,h->xic,spot.x,spot.y);
    else{
        if(h->ximPlacePending){h->ximPlaceDirty=1;return;}
        h->ximPlaceDirty=0;
        xcb_xim_nested_list attrs=xcb_xim_create_nested_list(h->xim,XCB_XIM_XNSpotLocation,&spot,NULL);
        if(attrs.data){
            h->ximPlacePending=1;h->ximPlaceDeadline=clipboard_now()+1000;
            if(!xcb_xim_set_ic_values(h->xim,h->xic,x_ime_positioned,h,XCB_XIM_XNPreeditAttributes,&attrs,NULL))h->ximPlacePending=0;
            free(attrs.data);
        }
    }
    xcb_flush(h->conn);
}
static void x_ime_created(xcb_xim_t *im,xcb_xic_t ic,void *user){
    VoaHost *h=user;uint64_t generation=h->ximCreating;h->ximCreating=0;
    if(h->ximClosing)return;
    if(!ic){h->ximStyle=0;x_ime_fallback(h);return;}
    if(generation!=h->imeGeneration||!h->ximFocused){
        xcb_xim_destroy_ic(im,ic,x_ime_destroyed,h);
        x_ime_reconcile(h);return;
    }
    h->xic=ic;h->ximGeneration=generation;
    xcb_xim_set_ic_focus(im,ic);
    native_ime_place(h);
    x_ime_send_next(h);
    xcb_flush(h->conn);
}
static void x_ime_reconcile(VoaHost *h){
    if(!h->xim||!h->ximConnected||!h->ximStyle||!h->imeGeneration||!h->ximFocused||h->ximCreating||h->xic||h->ximClosing)return;
    uint32_t style=h->ximStyle;h->ximCreating=h->imeGeneration;h->ximDeadline=clipboard_now()+1000;
    bool queued;
    if(style&XCB_IM_PreeditPosition){
        xcb_point_t spot={(int16_t)h->imeX,(int16_t)(h->imeY+h->imeH)};
        xcb_xim_nested_list attrs=xcb_xim_create_nested_list(h->xim,XCB_XIM_XNSpotLocation,&spot,NULL);
        queued=attrs.data&&xcb_xim_create_ic(h->xim,x_ime_created,h,XCB_XIM_XNInputStyle,&style,
            XCB_XIM_XNClientWindow,&h->window,XCB_XIM_XNFocusWindow,&h->window,XCB_XIM_XNPreeditAttributes,&attrs,NULL);
        free(attrs.data);
    }else queued=xcb_xim_create_ic(h->xim,x_ime_created,h,XCB_XIM_XNInputStyle,&style,
            XCB_XIM_XNClientWindow,&h->window,XCB_XIM_XNFocusWindow,&h->window,NULL);
    if(!queued){h->ximCreating=0;h->ximStyle=0;x_ime_fallback(h);}
    xcb_flush(h->conn);
}
static void native_ime_policy(VoaHost *h,uint64_t old,int keep){
    (void)old;
    if(h->fixture)return;
    x_ime_retire(h);
    if(!keep)h->ximKeyCount=0;
    x_key_reset(h);
    x_ime_reconcile(h);
}
static void x_ime_blur(VoaHost *h){
    uint64_t old=h->imeGeneration;h->ximFocused=0;h->imeGeneration=0;h->imeSession=0;h->imeActive=0;
    native_ime_policy(h,old,0);
}
static void x_ime_values(xcb_xim_t *im,xcb_im_get_im_values_reply_fr_t *reply,void *user){
    (void)im;
    VoaHost *h=user;
    h->ximQuerying=0;
    if(h->ximClosing||!reply||reply->im_attribute_returned.size!=1)return;
    xcb_im_ximattribute_fr_t *a=&reply->im_attribute_returned.items[0];
    h->ximStyle=x_ime_style(a->value,a->value_length);
    x_ime_reconcile(h);
}
static void x_ime_opened(xcb_xim_t *im,void *user){
    VoaHost *h=user;if(h->ximClosing)return;
    h->ximConnected=1;h->ximQuerying=1;h->ximDeadline=clipboard_now()+1000;
    if(!xcb_xim_get_im_values(im,x_ime_values,h,XCB_XIM_XNQueryInputStyle,NULL))h->ximQuerying=0;
}
static void x_ime_disconnected(xcb_xim_t *im,void *user){
    (void)im;VoaHost *h=user;
    h->ximConnected=0;h->ximQuerying=0;h->ximStyle=0;h->xic=0;h->ximCreating=0;h->ximGeneration=0;h->imeActive=0;h->ximWaiting=0;h->ximPlacePending=0;h->ximPlaceDirty=0;
    // Never replay a key already sent to a server, which might have committed.
    if(!h->ximClosing)x_ime_fallback(h);
}
static void x_ime_forwarded(xcb_xim_t *im,xcb_xic_t ic,xcb_key_press_event_t *event,void *user){
    (void)im;VoaHost *h=user;
    if(x_ime_current(h,ic)&&event->event==h->window){h->imeForward=1;x_ime_local(h,event);h->imeForward=0;}
}
static void x_ime_committed(xcb_xim_t *im,xcb_xic_t ic,uint32_t flag,char *str,uint32_t len,uint32_t *keysym,size_t count,void *user){
    (void)flag;(void)keysym;(void)count;
    VoaHost *h=user;
    if(!x_ime_current(h,ic)||!str||!len||len>1048576)return;
    size_t n=len;char *converted=NULL;
    if(xcb_xim_get_encoding(im)==XCB_XIM_COMPOUND_TEXT){
        converted=xcb_compound_text_to_utf8(str,len,&n);
        if(!converted)return;
        str=converted;
    }
    // Complete strings are correlated to the exact live XIM context.
    h->imeActive=h->ximGeneration;
    ime_commit(h,str,n);
    free(converted);
}
static pthread_once_t xim_encoding_once=PTHREAD_ONCE_INIT;
static void x_ime_init(VoaHost *h,int screen){
    const char *mods=getenv("XMODIFIERS");
    if(mods&&strcmp(mods,"@im=none")==0)return;
    pthread_once(&xim_encoding_once,xcb_compound_text_init);
    h->xim=xcb_xim_create(h->conn,screen,NULL);
    if(!h->xim)return;
    xcb_xim_set_use_utf8_string(h->xim,true);
    xcb_xim_im_callback cb={0};cb.forward_event=x_ime_forwarded;cb.commit_string=x_ime_committed;cb.disconnected=x_ime_disconnected;
    xcb_xim_set_im_callback(h->xim,&cb,h);
    xcb_xim_open(h->xim,x_ime_opened,true,h);
    xcb_flush(h->conn);
}
// xcb-imdkit does not expose the server's XIM_SYNC_REPLY. A subsequent
// GET_IC_VALUES (read-only protocol round trip) establishes an ordered reply
// boundary per forwarded key. Only one key is in flight and the actor's
// presented receipt gates any next key if a control event was produced.
static void x_ime_barrier(xcb_xim_t *im,xcb_xic_t ic,xcb_im_get_ic_values_reply_fr_t *reply,void *user){
    (void)im;(void)reply;VoaHost *h=user;
    if(x_ime_current(h,ic)){h->ximWaiting=0;x_ime_send_next(h);}
}
static void x_ime_send_next(VoaHost *h){
    if(!x_ime_current(h,h->xic)||!h->ximKeyCount||h->ximWaiting||h->imeGate||h->count)return;
    xcb_key_press_event_t keyEvent=h->ximKeys[0];
    memmove(h->ximKeys,h->ximKeys+1,(--h->ximKeyCount)*sizeof(keyEvent));
    h->ximWaiting=1;h->ximDeadline=clipboard_now()+1000;
    if(!xcb_xim_forward_event(h->xim,h->xic,&keyEvent)){
        h->failed=1;return;
    }
    if(!xcb_xim_get_ic_values(h->xim,h->xic,x_ime_barrier,h,XCB_XIM_XNInputStyle,NULL)){
        // Never replay a key already dispatched to the input method.
        h->failed=1;return;
    }
    xcb_flush(h->conn);
}
static void x_ime_key(VoaHost *h,xcb_key_press_event_t *event){
    if(x_ime_current(h,h->xic)||(h->ximCreating&&h->ximFocused&&h->imeGeneration)){
        if(h->ximKeyCount<sizeof(h->ximKeys)/sizeof(h->ximKeys[0])){
            h->ximKeys[h->ximKeyCount++]=*event;x_ime_send_next(h);
        }else h->failed=1;
    }else x_ime_local(h,event);
}
void voa_host_ime_ready(VoaHost *h){
    if(!on_owner(h)||h->count)return;
    h->imeGate=0;
    if(!h->fixture)x_ime_send_next(h);
}
static void x_ime_tick(VoaHost *h){
    if(((h->ximCreating||h->ximWaiting||h->ximQuerying)&&clipboard_now()>=h->ximDeadline)||(h->ximPlacePending&&clipboard_now()>=h->ximPlaceDeadline)){
        // Retire this entire connection before using local XKB. Only unsent
        // keys can be replayed; sent keys have an unknown outcome.
        x_ime_fallback(h);
        h->ximClosing=1;xcb_xim_close(h->xim);xcb_xim_destroy(h->xim);h->xim=NULL;
        h->ximCreating=0;h->xic=0;h->ximGeneration=0;h->ximWaiting=0;h->ximQuerying=0;h->ximPlacePending=0;h->ximPlaceDirty=0;
    }
    x_ime_send_next(h);
}
static void x_ime_close(VoaHost *h){
    h->ximClosing=1;h->ximKeyCount=0;x_ime_retire(h);
    if(h->xim){xcb_xim_close(h->xim);xcb_xim_destroy(h->xim);h->xim=NULL;}
}
