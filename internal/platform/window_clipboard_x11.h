// ICCCM text selection transfer. Every paste uses a distinct temporary X11
// requestor window, so late events from a timed-out request cannot be mistaken
// for a new one. Bound every payload and number of active outgoing INCRs.
#define VOA_CLIP_MAX 1048576u
#define VOA_CLIP_CHUNK 16384u
static void x_clipboard_init(VoaHost *h){
    h->clipboardAtom=atom(h,"CLIPBOARD");h->clipboardUTF8=atom(h,"UTF8_STRING");
    h->clipboardTargets=atom(h,"TARGETS");h->clipboardINCR=atom(h,"INCR");
    h->clipboardProperty=atom(h,"VOA_CLIPBOARD_TEXT");
}
static void x_clipboard_reader_clear(VoaHost *h){
    if(h->clipboardReader){xcb_destroy_window(h->conn,h->clipboardReader);h->clipboardReader=0;}
    h->clipboardIncremental=0;
}
static void x_clipboard_finish(VoaHost *h,int ok,const char *data,size_t size){
    x_clipboard_reader_clear(h);clipboard_done(h,ok,data,size);xcb_flush(h->conn);
}
static void x_clipboard_send_clear(VoaHost *h,size_t i){
    xcb_window_t window=h->clipboardSends[i].window;
    free(h->clipboardSends[i].data);memset(&h->clipboardSends[i],0,sizeof(h->clipboardSends[i]));
    if(window&&window!=h->window&&window!=h->clipboardReader){
        for(size_t j=0;j<8;j++)if(h->clipboardSends[j].window==window)return;
        uint32_t mask=0;xcb_change_window_attributes(h->conn,window,XCB_CW_EVENT_MASK,&mask);xcb_flush(h->conn);
    }
}
static void x_clipboard_close(VoaHost *h){
    x_clipboard_reader_clear(h);clipboard_wait_clear(h);
    for(size_t i=0;i<8;i++)x_clipboard_send_clear(h,i);
}
static int x_clipboard_start(VoaHost *h,uint64_t id,int write,const char *text,size_t size){
    if(!h->clipboardAtom||!h->clipboardUTF8||!h->clipboardTargets||!h->clipboardINCR||!h->clipboardProperty)return 0;
    if(h->clipboardRequest)x_clipboard_finish(h,0,NULL,0);
    if(write){
        char *copy=malloc(size+1);if(!copy)return 0;
        if(size){memcpy(copy,text,size);}copy[size]=0;
        int ok=checked(h->conn,xcb_set_selection_owner_checked(h->conn,h->window,h->clipboardAtom,XCB_CURRENT_TIME));
        xcb_get_selection_owner_reply_t *o=ok?xcb_get_selection_owner_reply(h->conn,xcb_get_selection_owner(h->conn,h->clipboardAtom),NULL):NULL;
        ok=o&&o->owner==h->window;free(o);
        if(ok){free(h->clipboardText);h->clipboardText=copy;h->clipboardSize=size;}else free(copy);
        clipboard_result(h,id,ok,NULL,0);return !h->failed;
    }
    h->clipboardRequest=id;h->clipboardDeadline=clipboard_now()+2000;
    xcb_window_t reader=xcb_generate_id(h->conn);uint32_t eventMask=XCB_EVENT_MASK_PROPERTY_CHANGE;
    if(!checked(h->conn,xcb_create_window_checked(h->conn,0,reader,h->root,0,0,1,1,0,XCB_WINDOW_CLASS_INPUT_ONLY,XCB_COPY_FROM_PARENT,XCB_CW_EVENT_MASK,&eventMask))){clipboard_done(h,0,NULL,0);return 1;}
    h->clipboardReader=reader;
    xcb_convert_selection(h->conn,reader,h->clipboardAtom,h->clipboardUTF8,h->clipboardProperty,XCB_CURRENT_TIME);xcb_flush(h->conn);return 1;
}
static void x_clipboard_lost(VoaHost *h,const xcb_selection_clear_event_t *e){
    if(e->selection!=h->clipboardAtom||e->owner!=h->window)return;
    // A queued clear may precede a subsequent successful acquisition of the
    // selection. Re-check actual ownership before dropping the new copy.
    xcb_get_selection_owner_reply_t *o=xcb_get_selection_owner_reply(h->conn,xcb_get_selection_owner(h->conn,h->clipboardAtom),NULL);
    int owns=o&&o->owner==h->window;free(o);
    if(!owns){free(h->clipboardText);h->clipboardText=NULL;h->clipboardSize=0;}
}
static void x_clipboard_serve(VoaHost *h,const xcb_selection_request_event_t *e){
    xcb_selection_notify_event_t reply={0};reply.response_type=XCB_SELECTION_NOTIFY;reply.time=e->time;
    reply.requestor=e->requestor;reply.selection=e->selection;reply.target=e->target;
    xcb_atom_t property=e->property?e->property:e->target;
    int ok=0, busy=0;
    for(size_t i=0;i<8;i++)if(h->clipboardSends[i].window==e->requestor&&h->clipboardSends[i].property==property)busy=1;
    if(!busy&&e->requestor!=h->root&&h->clipboardText&&e->owner==h->window&&e->selection==h->clipboardAtom&&property){
        if(e->target==h->clipboardTargets){
            xcb_atom_t targets[]={h->clipboardTargets,h->clipboardUTF8};
            ok=checked(h->conn,xcb_change_property_checked(h->conn,XCB_PROP_MODE_REPLACE,e->requestor,property,XCB_ATOM_ATOM,32,2,targets));
        }else if(e->target==h->clipboardUTF8){
            if(h->clipboardSize<=VOA_CLIP_CHUNK){
                ok=checked(h->conn,xcb_change_property_checked(h->conn,XCB_PROP_MODE_REPLACE,e->requestor,property,h->clipboardUTF8,8,(uint32_t)h->clipboardSize,h->clipboardText));
            }else{
                size_t slot=8;int duplicate=0;
                for(size_t i=0;i<8;i++){
                    if(!h->clipboardSends[i].window&&slot==8)slot=i;
                    if(h->clipboardSends[i].window==e->requestor&&h->clipboardSends[i].property==property)duplicate=1;
                }
                if(slot<8&&!duplicate){
                    char *data=malloc(h->clipboardSize);
                    if(data){
                        memcpy(data,h->clipboardText,h->clipboardSize);uint32_t size=(uint32_t)h->clipboardSize;
                        uint32_t mask=XCB_EVENT_MASK_PROPERTY_CHANGE;
                        // The requestor may be another window in our own client;
                        // the dedicated reader already selects PropertyChange.
                        ok=(e->requestor==h->clipboardReader||e->requestor==h->window||checked(h->conn,xcb_change_window_attributes_checked(h->conn,e->requestor,XCB_CW_EVENT_MASK,&mask)))&&
                           checked(h->conn,xcb_change_property_checked(h->conn,XCB_PROP_MODE_REPLACE,e->requestor,property,h->clipboardINCR,32,1,&size));
                        if(ok){h->clipboardSends[slot].window=e->requestor;h->clipboardSends[slot].property=property;h->clipboardSends[slot].size=h->clipboardSize;h->clipboardSends[slot].data=data;h->clipboardSends[slot].deadline=clipboard_now()+2000;}else free(data);
                    }
                }
            }
        }
    }
    reply.property=ok?property:XCB_ATOM_NONE;
    xcb_send_event(h->conn,0,e->requestor,XCB_EVENT_MASK_NO_EVENT,(const char*)&reply);xcb_flush(h->conn);
}
static void x_clipboard_read(VoaHost *h,int first){
    xcb_get_property_reply_t *p=xcb_get_property_reply(h->conn,xcb_get_property(h->conn,1,h->clipboardReader,h->clipboardProperty,XCB_GET_PROPERTY_TYPE_ANY,0,(VOA_CLIP_MAX/4)+1),NULL);
    if(!p){x_clipboard_finish(h,0,NULL,0);return;}
    size_t size=(size_t)xcb_get_property_value_length(p);const char *data=xcb_get_property_value(p);
    if(first&&p->type==h->clipboardINCR&&p->format==32&&size==4&&!p->bytes_after){
        uint32_t n;memcpy(&n,data,4);free(p);
        if(n>VOA_CLIP_MAX){x_clipboard_finish(h,0,NULL,0);return;}
        h->clipboardIncremental=1;xcb_flush(h->conn);return;
    }
    if(p->type!=h->clipboardUTF8||p->format!=8||p->bytes_after||size>VOA_CLIP_MAX-h->clipboardPendingSize||(size&&memchr(data,0,size))){free(p);x_clipboard_finish(h,0,NULL,0);return;}
    if(first){x_clipboard_finish(h,1,data,size);free(p);return;}
    if(!size){free(p);x_clipboard_finish(h,1,h->clipboardPending,h->clipboardPendingSize);return;}
    char *next=realloc(h->clipboardPending,h->clipboardPendingSize+size);
    if(!next){free(p);x_clipboard_finish(h,0,NULL,0);return;}
    h->clipboardPending=next;memcpy(next+h->clipboardPendingSize,data,size);h->clipboardPendingSize+=size;free(p);xcb_flush(h->conn);
}
static void x_clipboard_notify(VoaHost *h,const xcb_selection_notify_event_t *e){
    if(!h->clipboardRequest||e->requestor!=h->clipboardReader||e->selection!=h->clipboardAtom||e->target!=h->clipboardUTF8||h->clipboardIncremental)return;
    if(e->property!=h->clipboardProperty){x_clipboard_finish(h,0,NULL,0);return;}
    x_clipboard_read(h,1);
}
static void x_clipboard_property(VoaHost *h,const xcb_property_notify_event_t *e){
    if(h->clipboardIncremental&&e->window==h->clipboardReader&&e->atom==h->clipboardProperty&&e->state==XCB_PROPERTY_NEW_VALUE){x_clipboard_read(h,0);return;}
    if(e->state!=XCB_PROPERTY_DELETE)return;
    for(size_t i=0;i<8;i++)if(h->clipboardSends[i].window==e->window&&h->clipboardSends[i].property==e->atom){
        size_t remaining=h->clipboardSends[i].size-h->clipboardSends[i].offset;
        uint32_t chunk=(uint32_t)(remaining>VOA_CLIP_CHUNK?VOA_CLIP_CHUNK:remaining);
        int ok=checked(h->conn,xcb_change_property_checked(h->conn,XCB_PROP_MODE_REPLACE,e->window,e->atom,h->clipboardUTF8,8,chunk,h->clipboardSends[i].data+h->clipboardSends[i].offset));
        if(!ok||!chunk)x_clipboard_send_clear(h,i);else h->clipboardSends[i].offset+=chunk;
        xcb_flush(h->conn);return;
    }
}
static void x_clipboard_tick(VoaHost *h){
    uint64_t now=clipboard_now();
    if(h->clipboardRequest&&now>=h->clipboardDeadline)x_clipboard_finish(h,0,NULL,0);
    for(size_t i=0;i<8;i++)if(h->clipboardSends[i].window&&now>=h->clipboardSends[i].deadline)x_clipboard_send_clear(h,i);
}
