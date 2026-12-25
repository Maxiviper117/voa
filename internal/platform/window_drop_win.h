// OLE drop target lives on the native window's STA. It advertises COPY only;
// the source never relinquishes ownership based on an asynchronous app edit.
typedef struct { IDropTarget iface; LONG refs; VoaHost *host; int offered; } VoaWinDrop;
static HRESULT STDMETHODCALLTYPE win_drop_query(IDropTarget *self,REFIID id,void **out){
    if(!out)return E_POINTER;
    *out=NULL;
    if(IsEqualIID(id,&IID_IUnknown)||IsEqualIID(id,&IID_IDropTarget)){*out=self;IDropTarget_AddRef(self);return S_OK;}
    return E_NOINTERFACE;
}
static ULONG STDMETHODCALLTYPE win_drop_add(IDropTarget *self){return (ULONG)InterlockedIncrement(&((VoaWinDrop*)self)->refs);}
static ULONG STDMETHODCALLTYPE win_drop_release(IDropTarget *self){VoaWinDrop *d=(void*)self;LONG refs=InterlockedDecrement(&d->refs);if(!refs)free(d);return (ULONG)refs;}
static FORMATETC win_drop_format(int format){FORMATETC f={0};f.cfFormat=format==2?CF_HDROP:CF_UNICODETEXT;f.dwAspect=DVASPECT_CONTENT;f.lindex=-1;f.tymed=TYMED_HGLOBAL;return f;}
static int win_drop_offered(IDataObject *obj){int offered=0;if(!obj)return 0;for(int i=1;i<=2;i++){FORMATETC f=win_drop_format(i);if(IDataObject_QueryGetData(obj,&f)==S_OK)offered|=i;}return offered;}
static int win_drop_match(VoaWinDrop *d,POINTL pos,DWORD effect,VoaDropZone *zone){
    if(!d->host||!(effect&DROPEFFECT_COPY))return 0;
    POINT p={pos.x,pos.y};if(!ScreenToClient(d->host->hwnd,&p))return 0;
    return drop_match(d->host,p.x,p.y,d->offered,zone);
}
static HRESULT STDMETHODCALLTYPE win_drop_enter(IDropTarget *self,IDataObject *obj,DWORD keys,POINTL pos,DWORD *effect){
    (void)keys;VoaWinDrop *d=(void*)self;d->offered=win_drop_offered(obj);VoaDropZone z;
    if(!effect)return E_POINTER;
    *effect=win_drop_match(d,pos,*effect,&z)?DROPEFFECT_COPY:DROPEFFECT_NONE;return S_OK;
}
static HRESULT STDMETHODCALLTYPE win_drop_over(IDropTarget *self,DWORD keys,POINTL pos,DWORD *effect){
    (void)keys;VoaDropZone z;if(!effect)return E_POINTER;
    *effect=win_drop_match((void*)self,pos,*effect,&z)?DROPEFFECT_COPY:DROPEFFECT_NONE;return S_OK;
}
static HRESULT STDMETHODCALLTYPE win_drop_leave(IDropTarget *self){((VoaWinDrop*)self)->offered=0;return S_OK;}
static char *win_drop_data(STGMEDIUM *medium,int format,size_t *size){
    if(medium->tymed!=TYMED_HGLOBAL||!medium->hGlobal)return NULL;
    if(format==1){
        size_t units=GlobalSize(medium->hGlobal)/sizeof(WCHAR);if(!units||units>1048577)return NULL;
        const WCHAR *wide=GlobalLock(medium->hGlobal);if(!wide)return NULL;
        size_t n=0;while(n<units&&wide[n])n++;
        char *raw=NULL;
        if(n<units&&n){int bytes=WideCharToMultiByte(CP_UTF8,WC_ERR_INVALID_CHARS,wide,(int)n,NULL,0,NULL,NULL);if(bytes>0&&bytes<=1048576){raw=malloc((size_t)bytes);if(raw&&WideCharToMultiByte(CP_UTF8,WC_ERR_INVALID_CHARS,wide,(int)n,raw,bytes,NULL,NULL)==bytes)*size=(size_t)bytes;else{free(raw);raw=NULL;}}}
        GlobalUnlock(medium->hGlobal);return raw;
    }
    size_t blockSize=GlobalSize(medium->hGlobal);
    if(blockSize<sizeof(DROPFILES)||blockSize>2*1048576+sizeof(DROPFILES))return NULL;
    const DROPFILES *header=GlobalLock(medium->hGlobal);if(!header)return NULL;
    size_t offset=header->pFiles;int wide=header->fWide!=0;int valid=offset>=sizeof(DROPFILES)&&offset<blockSize;
    if(valid){const unsigned char *list=(const unsigned char*)header+offset;size_t n=blockSize-offset;valid=0;
        if(wide&&offset%sizeof(WCHAR)==0){for(size_t i=0;i+3<n;i+=2)if(!list[i]&&!list[i+1]&&!list[i+2]&&!list[i+3]){valid=1;break;}}
        if(!wide){for(size_t i=0;i+1<n;i++)if(!list[i]&&!list[i+1]){valid=1;break;}}
    }
    GlobalUnlock(medium->hGlobal);if(!valid)return NULL;
    HDROP drop=(HDROP)medium->hGlobal;UINT count=DragQueryFileW(drop,0xffffffff,NULL,0);
    if(!count||count>256)return NULL;
    char *raw=malloc(1048576);if(!raw)return NULL;
    size_t used=0;
    for(UINT i=0;i<count;i++){
        UINT units=DragQueryFileW(drop,i,NULL,0);if(!units||units>32767)goto fail;
        WCHAR *wide=malloc(((size_t)units+1)*sizeof(WCHAR));if(!wide)goto fail;
        UINT got=DragQueryFileW(drop,i,wide,units+1);
        int bytes=got==units?WideCharToMultiByte(CP_UTF8,WC_ERR_INVALID_CHARS,wide,(int)units,NULL,0,NULL,NULL):0;
        if(bytes<=0||used+(size_t)bytes+(i?1:0)>1048576){free(wide);goto fail;}
        if(i)raw[used++]=0;
        int converted=WideCharToMultiByte(CP_UTF8,WC_ERR_INVALID_CHARS,wide,(int)units,raw+used,bytes,NULL,NULL);free(wide);
        if(converted!=bytes)goto fail;
        used+=(size_t)bytes;
    }
    *size=used;return raw;
fail:free(raw);return NULL;
}
static HRESULT STDMETHODCALLTYPE win_drop_commit(IDropTarget *self,IDataObject *obj,DWORD keys,POINTL pos,DWORD *effect){
    (void)keys;VoaWinDrop *d=(void*)self;VoaDropZone zone,now;
    if(!effect)return E_POINTER;
    DWORD requested=*effect;*effect=DROPEFFECT_NONE;
    int format=win_drop_match(d,pos,requested,&zone);
    if(format&&obj){
        FORMATETC f=win_drop_format(format);STGMEDIUM medium={0};
        if(IDataObject_GetData(obj,&f,&medium)==S_OK){
            size_t size=0;char *data=win_drop_data(&medium,format,&size);ReleaseStgMedium(&medium);
            if(data&&win_drop_match(d,pos,requested,&now)==format&&now.id==zone.id&&now.revision>=zone.revision&&drop_emit(d->host,zone,format,0,data,size))*effect=DROPEFFECT_COPY;
            free(data);
        }
    }
    d->offered=0;return S_OK;
}
static IDropTargetVtbl win_drop_vtable={win_drop_query,win_drop_add,win_drop_release,win_drop_enter,win_drop_over,win_drop_leave,win_drop_commit};
static void win_drop_close(VoaHost *h){
    if(h->dropRegistered){RevokeDragDrop(h->hwnd);h->dropRegistered=0;}
    if(h->dropTarget){VoaWinDrop *d=h->dropTarget;d->host=NULL;IDropTarget_Release(&d->iface);h->dropTarget=NULL;}
    if(h->oleReady){OleUninitialize();h->oleReady=0;}
}
static int native_drop_advertise(VoaHost *h,int active){
    // Keep the STA registration until window shutdown. OLE GetData can pump
    // nested messages and re-enter presentation; do not revoke a live callback.
    if(!active)return 1;
    if(h->dropRegistered)return 1;
    if(FAILED(OleInitialize(NULL)))return 0;
    h->oleReady=1;
    VoaWinDrop *d=calloc(1,sizeof(*d));if(!d){win_drop_close(h);return 0;}
    d->iface.lpVtbl=&win_drop_vtable;d->refs=1;d->host=h;h->dropTarget=d;
    if(FAILED(RegisterDragDrop(h->hwnd,&d->iface))){win_drop_close(h);return 0;}
    h->dropRegistered=1;return 1;
}
