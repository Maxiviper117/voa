// XDND v3-v5 receive-only, COPY-only. Selection data is requested only after
// XdndDrop on an advertised zone. A unique requestor window isolates timeouts.
static void x_drop_init(VoaHost *h){
    h->xdAware=atom(h,"XdndAware");h->xdEnter=atom(h,"XdndEnter");h->xdPosition=atom(h,"XdndPosition");h->xdStatus=atom(h,"XdndStatus");h->xdLeave=atom(h,"XdndLeave");h->xdDrop=atom(h,"XdndDrop");h->xdFinished=atom(h,"XdndFinished");h->xdSelection=atom(h,"XdndSelection");h->xdTypes=atom(h,"XdndTypeList");h->xdCopy=atom(h,"XdndActionCopy");h->xdURI=atom(h,"text/uri-list");h->xdText=atom(h,"text/plain;charset=utf-8");h->xdActions=atom(h,"XdndActionList");
}
static void x_drop_send(VoaHost *h,xcb_atom_t kind,uint32_t flags,uint32_t action){
    if(!h->xdSource||!h->conn)return;
    xcb_client_message_event_t e={0};e.response_type=XCB_CLIENT_MESSAGE;e.format=32;e.type=kind;e.window=h->xdSource;
    e.data.data32[0]=h->window;e.data.data32[1]=flags;
    if(kind==h->xdFinished)e.data.data32[2]=action;else e.data.data32[4]=action;
    xcb_send_event(h->conn,0,h->xdSource,XCB_EVENT_MASK_NO_EVENT,(const char*)&e);xcb_flush(h->conn);
}
static void x_drop_clear(VoaHost *h,int finish){
    if(finish&&(h->xdReader||h->xdAwaitSerial))x_drop_send(h,h->xdFinished,0,0);
    if(h->xdReader){xcb_destroy_window(h->conn,h->xdReader);h->xdReader=0;}h->xdAwaitSerial=0;
    free(h->xdData);h->xdData=NULL;h->xdSize=0;h->xdSource=0;h->xdFormat=h->xdOffered=h->xdIncremental=h->xdCanCopy=0;h->xdTarget=0;
    if(h->conn)xcb_flush(h->conn);
}
static int native_drop_advertise(VoaHost *h,int active){
    if(!h->xdAware||!h->xdSelection||!h->xdURI||!h->clipboardUTF8)return 0;
    if(!active){if(!h->xdAwaitSerial)x_drop_clear(h,1);return checked(h->conn,xcb_delete_property_checked(h->conn,h->window,h->xdAware));}
    uint32_t version=5;return checked(h->conn,xcb_change_property_checked(h->conn,XCB_PROP_MODE_REPLACE,h->window,h->xdAware,XCB_ATOM_ATOM,32,1,&version));
}
static void x_drop_type(VoaHost *h,xcb_atom_t type){
    if(type==h->xdURI)h->xdOffered|=2;
    if(type==h->clipboardUTF8||type==h->xdText){h->xdOffered|=1;if(!h->xdTarget||type==h->clipboardUTF8)h->xdTarget=type;}
}
static void x_drop_finish(VoaHost *h,int ok,const char *data,size_t size){
    VoaDropZone now;
    if(ok&&(drop_match(h,h->xdX,h->xdY,h->xdOffered,&now)!=h->xdFormat||now.id!=h->xdZone.id||now.revision<h->xdZone.revision))ok=0;
    if(ok)ok=drop_emit(h,h->xdZone,h->xdFormat,h->xdFormat==2,data,size);
    if(!ok){x_drop_send(h,h->xdFinished,0,0);x_drop_clear(h,0);return;}
    // Defer success to the exact actor receipt. A malformed payload or retired
    // target is not reported as an accepted drop. Bound the wait even if the
    // application is backpressured and never acknowledges.
    if(h->xdReader){xcb_destroy_window(h->conn,h->xdReader);h->xdReader=0;}
    free(h->xdData);h->xdData=NULL;h->xdSize=0;h->xdIncremental=0;
    h->xdAwaitSerial=h->dropSerial;h->xdDeadline=clipboard_now()+2000;xcb_flush(h->conn);
}
static void x_drop_message(VoaHost *h,const xcb_client_message_event_t *e){
    if(e->format!=32||e->window!=h->window)return;
    const uint32_t *v=e->data.data32;
    if(e->type==h->xdEnter){
        x_drop_clear(h,1);if(!h->dropZoneCount||!v[0])return;
        unsigned version=v[1]>>24;if(version<3||version>5)return;
        h->xdSource=v[0];h->xdVersion=(int)version;
        xcb_get_property_reply_t *actions=xcb_get_property_reply(h->conn,xcb_get_property(h->conn,0,h->xdSource,h->xdActions,XCB_ATOM_ATOM,0,64),NULL);
        if(actions&&actions->type==XCB_ATOM_ATOM&&actions->format==32&&!actions->bytes_after){const xcb_atom_t *types=xcb_get_property_value(actions);for(int i=0;i<xcb_get_property_value_length(actions)/4;i++)if(types[i]==h->xdCopy)h->xdCanCopy=1;}
        free(actions);
        if(v[1]&1){
            xcb_get_property_reply_t *p=xcb_get_property_reply(h->conn,xcb_get_property(h->conn,0,h->xdSource,h->xdTypes,XCB_ATOM_ATOM,0,256),NULL);
            if(p&&p->type==XCB_ATOM_ATOM&&p->format==32&&!p->bytes_after){const xcb_atom_t *types=xcb_get_property_value(p);for(int i=0;i<xcb_get_property_value_length(p)/4;i++)x_drop_type(h,types[i]);}
            free(p);
        }else for(int i=2;i<5;i++)x_drop_type(h,v[i]);
        return;
    }
    if(!h->xdSource||v[0]!=h->xdSource)return;
    if(e->type==h->xdLeave){x_drop_clear(h,1);return;}
    if(e->type==h->xdPosition&&!h->xdReader&&!h->xdAwaitSerial){
        int16_t x=(int16_t)(v[2]>>16),y=(int16_t)v[2];
        xcb_translate_coordinates_reply_t *p=xcb_translate_coordinates_reply(h->conn,xcb_translate_coordinates(h->conn,h->root,h->window,x,y),NULL);
        h->xdFormat=0;
        if(p&&(v[4]==h->xdCopy||h->xdCanCopy)){h->xdX=p->dst_x;h->xdY=p->dst_y;h->xdFormat=drop_match(h,h->xdX,h->xdY,h->xdOffered,&h->xdZone);}free(p);
        x_drop_send(h,h->xdStatus,h->xdFormat?3:2,h->xdFormat?h->xdCopy:0);return;
    }
    if(e->type!=h->xdDrop||h->xdReader||h->xdAwaitSerial)return;
    VoaDropZone now;
    if(!h->xdFormat||drop_match(h,h->xdX,h->xdY,h->xdOffered,&now)!=h->xdFormat||now.id!=h->xdZone.id){x_drop_finish(h,0,NULL,0);return;}
    h->xdZone=now;
    xcb_get_selection_owner_reply_t *owner=xcb_get_selection_owner_reply(h->conn,xcb_get_selection_owner(h->conn,h->xdSelection),NULL);
    int owns=owner&&owner->owner==h->xdSource;free(owner);if(!owns){x_drop_finish(h,0,NULL,0);return;}
    uint32_t mask=XCB_EVENT_MASK_PROPERTY_CHANGE;xcb_window_t reader=xcb_generate_id(h->conn);
    if(!checked(h->conn,xcb_create_window_checked(h->conn,0,reader,h->root,0,0,1,1,0,XCB_WINDOW_CLASS_INPUT_ONLY,XCB_COPY_FROM_PARENT,XCB_CW_EVENT_MASK,&mask))){x_drop_finish(h,0,NULL,0);return;}
    h->xdReader=reader;h->xdDeadline=clipboard_now()+2000;
    if(h->xdFormat==2)h->xdTarget=h->xdURI;
    xcb_convert_selection(h->conn,reader,h->xdSelection,h->xdTarget,h->clipboardProperty,v[2]);xcb_flush(h->conn);
}
static void x_drop_read(VoaHost *h,int first){
    xcb_get_property_reply_t *p=xcb_get_property_reply(h->conn,xcb_get_property(h->conn,1,h->xdReader,h->clipboardProperty,XCB_GET_PROPERTY_TYPE_ANY,0,VOA_CLIP_MAX/4+1),NULL);
    if(!p){x_drop_finish(h,0,NULL,0);return;}
    size_t size=(size_t)xcb_get_property_value_length(p);const char *data=xcb_get_property_value(p);
    if(first&&p->type==h->clipboardINCR&&p->format==32&&size==4&&!p->bytes_after){uint32_t n;memcpy(&n,data,4);free(p);if(n>VOA_CLIP_MAX){x_drop_finish(h,0,NULL,0);return;}h->xdIncremental=1;xcb_flush(h->conn);return;}
    if(p->type!=h->xdTarget||p->format!=8||p->bytes_after||size>VOA_CLIP_MAX-h->xdSize||(size&&memchr(data,0,size))){free(p);x_drop_finish(h,0,NULL,0);return;}
    if(first){x_drop_finish(h,1,data,size);free(p);return;}
    if(!size){free(p);x_drop_finish(h,1,h->xdData,h->xdSize);return;}
    char *next=realloc(h->xdData,h->xdSize+size);if(!next){free(p);x_drop_finish(h,0,NULL,0);return;}
    h->xdData=next;memcpy(next+h->xdSize,data,size);h->xdSize+=size;free(p);xcb_flush(h->conn);
}
static void x_drop_notify(VoaHost *h,const xcb_selection_notify_event_t *e){
    if(!h->xdReader||e->requestor!=h->xdReader||e->selection!=h->xdSelection||e->target!=h->xdTarget||h->xdIncremental)return;
    if(e->property!=h->clipboardProperty){x_drop_finish(h,0,NULL,0);return;}x_drop_read(h,1);
}
static void x_drop_property(VoaHost *h,const xcb_property_notify_event_t *e){if(h->xdReader&&h->xdIncremental&&e->window==h->xdReader&&e->atom==h->clipboardProperty&&e->state==XCB_PROPERTY_NEW_VALUE)x_drop_read(h,0);}
static void x_drop_tick(VoaHost *h){if(h->xdReader&&clipboard_now()>=h->xdDeadline)x_drop_finish(h,0,NULL,0);else if(h->xdAwaitSerial&&clipboard_now()>=h->xdDeadline)x_drop_clear(h,1);}
