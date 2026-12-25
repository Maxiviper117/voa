// Native IMM32 composition uses the OS-owned preedit/candidate UI. Consume
// GCS_RESULTSTR ourselves and never forward WM_IME_CHAR (the default window
// procedure translates it into WM_CHAR, duplicating the result).
static void native_ime_place(VoaHost *h){
    if(h->fixture||!h->hwnd||!h->imeGeneration)return;
    HIMC im=ImmGetContext(h->hwnd);
    if(!im)return;
    COMPOSITIONFORM form={0};form.dwStyle=CFS_POINT;form.ptCurrentPos.x=h->imeX;form.ptCurrentPos.y=h->imeY;
    ImmSetCompositionWindow(im,&form);
    CANDIDATEFORM candidate={0};candidate.dwStyle=CFS_EXCLUDE;candidate.ptCurrentPos.x=h->imeX;candidate.ptCurrentPos.y=h->imeY+h->imeH;
    candidate.rcArea.left=h->imeX;candidate.rcArea.top=h->imeY;candidate.rcArea.right=h->imeX+h->imeW;candidate.rcArea.bottom=h->imeY+h->imeH;
    ImmSetCandidateWindow(im,&candidate);
    ImmReleaseContext(h->hwnd,im);
}
static void win_ime_reset(VoaHost *h){
    if(h->fixture||!h->hwnd)return;
    h->imeRetiring=1;
    HIMC im=ImmGetContext(h->hwnd);
    if(im){ImmNotifyIME(im,NI_COMPOSITIONSTR,CPS_CANCEL,0);ImmReleaseContext(h->hwnd,im);}
    h->imeRetiring=0;
}
static void native_ime_policy(VoaHost *h,uint64_t old,int keep){
    (void)keep;
    if(h->fixture||!h->hwnd)return;
    h->surrogate=0;
    if(old)win_ime_reset(h);
    // Restore the default window input context when an editor is presented.
    // No composition can target an unfocused button or plain window.
    h->imeRetiring=1;ImmAssociateContextEx(h->hwnd,NULL,h->imeGeneration?IACE_DEFAULT:0);h->imeRetiring=0;
}
void voa_host_ime_ready(VoaHost *h){if(on_owner(h)&&!h->count)h->imeGate=0;}
static void win_ime_cancel(VoaHost *h){
    uint64_t old=h->imeGeneration;
    h->imeActive=0;h->imeGeneration=0;h->imeSession=0;
    native_ime_policy(h,old,0);
}
static void win_ime_result(VoaHost *h){
    if(!h->imeActive||h->imeActive!=h->imeGeneration)return;
    HIMC im=ImmGetContext(h->hwnd);
    if(!im)return;
    LONG bytes=ImmGetCompositionStringW(im,GCS_RESULTSTR,NULL,0);
    if(bytes>0&&bytes<=1048576&&bytes%sizeof(WCHAR)==0){
        WCHAR *wide=malloc((size_t)bytes);
        if(wide){
            if(ImmGetCompositionStringW(im,GCS_RESULTSTR,wide,(DWORD)bytes)==bytes){
                int units=(int)(bytes/sizeof(WCHAR));
                int count=WideCharToMultiByte(CP_UTF8,WC_ERR_INVALID_CHARS,wide,units,NULL,0,NULL,NULL);
                if(count>0&&count<=1048576){
                    char *out=malloc((size_t)count);
                    if(out){
                        if(WideCharToMultiByte(CP_UTF8,WC_ERR_INVALID_CHARS,wide,units,out,count,NULL,NULL)==count)ime_commit(h,out,(size_t)count);
                        free(out);
                    }
                }
            }
            free(wide);
        }
    }
    ImmReleaseContext(h->hwnd,im);
}
