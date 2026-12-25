//go:build android && cgo

#include "native_android.h"
#include "pixels.h"
#include <android/native_window.h>
#include <android/native_window_jni.h>

uintptr_t voa_android_from_surface(uintptr_t env, uintptr_t surface) {
    if (!env || !surface) return 0;
    /* ANativeWindow_fromSurface returns an acquired native reference. */
    return (uintptr_t)ANativeWindow_fromSurface((JNIEnv*)env, (jobject)surface);
}
void voa_android_acquire(uintptr_t window) {
    if (window) ANativeWindow_acquire((ANativeWindow*)window);
}
void voa_android_release(uintptr_t window) {
    if (window) ANativeWindow_release((ANativeWindow*)window);
}

int voa_android_present(uintptr_t handle, const uint32_t *src, int w, int h,
                        int left, int top, int right, int bottom, int *copied) {
    ANativeWindow *window=(ANativeWindow*)handle;
    if (!copied) return VOA_ANDROID_INVALID;
    *copied=0;
    if (!window || !src || w<1 || h<1 || w>16384 || h>16384 ||
        (int64_t)w*h>(32<<20) || left<0 || top<0 || right>w || bottom>h ||
        right<=left || bottom<=top) return VOA_ANDROID_INVALID;
    /* The SurfaceHolder callback supplies dimensions. Never scale an old
       source into unexpectedly changed native geometry. */
    if (ANativeWindow_getWidth(window)!=w || ANativeWindow_getHeight(window)!=h)
        return VOA_ANDROID_DEFERRED;
    ARect dirty={left,top,right,bottom};
    ANativeWindow_Buffer buffer={0};
    if (ANativeWindow_lock(window,&buffer,&dirty)<0) return VOA_ANDROID_DEFERRED;
    /* Android may expand dirty bounds as buffers rotate, so redraw every
       returned pixel from the complete Voa canvas. A successful lock must
       always be balanced with unlockAndPost, even on geometry failure. */
    int status=VOA_ANDROID_OK;
    if (buffer.width!=w || buffer.height!=h) status=VOA_ANDROID_DEFERRED;
    else if (buffer.format!=WINDOW_FORMAT_RGBA_8888 && buffer.format!=WINDOW_FORMAT_RGBX_8888)
        status=VOA_ANDROID_INVALID;
    else if (dirty.left>left || dirty.top>top || dirty.right<right || dirty.bottom<bottom)
        status=VOA_ANDROID_INVALID;
    else {
        int pixels=voa_android_copy_rgba(src,w,h,(uint32_t*)buffer.bits,buffer.stride,
            dirty.left,dirty.top,dirty.right,dirty.bottom);
        if (!pixels) status=VOA_ANDROID_INVALID;
        else *copied=pixels;
    }
    if (ANativeWindow_unlockAndPost(window)<0) return VOA_ANDROID_POST_FAILED;
    return status;
}
