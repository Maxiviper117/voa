// Called only by the native window owner. Clipboard contention is retried
// across event pumps rather than sleeping or running a nested message loop.
static void win_clipboard_tick(VoaHost *h){
    if(!h->clipboardRequest||h->closing)return;
    if(clipboard_now()>=h->clipboardDeadline){clipboard_done(h,0,NULL,0);return;}
    if(!OpenClipboard(h->hwnd))return;
    if(h->clipboardWrite){
        size_t n=h->clipboardPendingSize;
        // Windows CF_UNICODETEXT convention uses CRLF. Allocate before
        // EmptyClipboard so allocation/validation failures leave it intact.
        char *crlf=malloc(n*2+1);size_t m=0;int ok=0;
        if(crlf){
            for(size_t i=0;i<n;i++){
                char c=h->clipboardPending[i];
                if(c=='\n'&&(i==0||h->clipboardPending[i-1]!='\r'))crlf[m++]='\r';
                crlf[m++]=c;
            }
            crlf[m]=0;
            int units=MultiByteToWideChar(CP_UTF8,MB_ERR_INVALID_CHARS,crlf,-1,NULL,0);
            if(units>0){
                HGLOBAL handle=GlobalAlloc(GMEM_MOVEABLE,(size_t)units*sizeof(WCHAR));
                if(handle){
                    WCHAR *wide=GlobalLock(handle);
                    if(wide){
                        int converted=MultiByteToWideChar(CP_UTF8,MB_ERR_INVALID_CHARS,crlf,-1,wide,units);
                        GlobalUnlock(handle);
                        if(converted==units&&EmptyClipboard()&&SetClipboardData(CF_UNICODETEXT,handle)){ok=1;handle=NULL;}
                    }
                    if(handle)GlobalFree(handle);
                }
            }
            free(crlf);
        }
        CloseClipboard();clipboard_done(h,ok,NULL,0);return;
    }
    char *utf8=NULL;int bytes=0;
    HGLOBAL data=GetClipboardData(CF_UNICODETEXT);
    if(data){
        size_t units=GlobalSize(data)/sizeof(WCHAR);
        // Reject malformed/unbounded owner data before scanning or conversion.
        if(units&&units<=1048577){
            const WCHAR *wide=GlobalLock(data);
            if(wide){
                size_t n=0;while(n<units&&wide[n])n++;
                if(n<units){
                    bytes=WideCharToMultiByte(CP_UTF8,WC_ERR_INVALID_CHARS,wide,(int)n+1,NULL,0,NULL,NULL);
                    if(bytes>0&&bytes<=1048577){
                        utf8=malloc((size_t)bytes);
                        if(utf8&&WideCharToMultiByte(CP_UTF8,WC_ERR_INVALID_CHARS,wide,(int)n+1,utf8,bytes,NULL,NULL)!=bytes){free(utf8);utf8=NULL;}
                    }
                }
                GlobalUnlock(data);
            }
        }
    }
    CloseClipboard();clipboard_done(h,utf8!=NULL,utf8,utf8?(size_t)bytes-1:0);free(utf8);
}
