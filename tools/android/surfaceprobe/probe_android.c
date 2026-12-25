//go:build android && cgo
#include "probe_android.h"
#include <android/configuration.h>
#include <android/log.h>
#include <android/native_window.h>

extern uintptr_t voaProbeCreate(void);
extern int voaProbeAttach(uintptr_t, uintptr_t, int, int, double);
extern int voaProbeRedraw(uintptr_t);
extern void voaProbeDetach(uintptr_t, uintptr_t);
extern void voaProbeDestroy(uintptr_t);

static double density_for(ANativeActivity *activity) {
    AConfiguration *config=AConfiguration_new();
    if (!config) return 1.;
    AConfiguration_fromAssetManager(config,activity->assetManager);
    int density=AConfiguration_getDensity(config);
    AConfiguration_delete(config);
    if (density<80 || density>1280) return 1.;
    return (double)density/160.;
}
static void created(ANativeActivity *activity, ANativeWindow *window) {
    if (!activity->instance) return;
    if (!voaProbeAttach((uintptr_t)activity->instance,(uintptr_t)window,
                        ANativeWindow_getWidth(window),ANativeWindow_getHeight(window),
                        density_for(activity)))
        voa_probe_log_failure("surface unavailable");
}
static void resized(ANativeActivity *activity, ANativeWindow *window) { created(activity,window); }
static void redraw(ANativeActivity *activity, ANativeWindow *window) {
    (void)window;
    if (!activity->instance) return;
    /* Android requires this synchronous redraw barrier. Drawing itself
       stays on the Go renderer goroutine. */
    if (!voaProbeRedraw((uintptr_t)activity->instance))
        voa_probe_log_failure("redraw did not present");
}
static void destroyed(ANativeActivity *activity, ANativeWindow *window) {
    /* Android requires the drawing thread to be quiescent before return. */
    if (!activity->instance) return;
    voaProbeDetach((uintptr_t)activity->instance,(uintptr_t)window);
}
static void destroy_activity(ANativeActivity *activity) {
    if (activity->instance) voaProbeDestroy((uintptr_t)activity->instance);
    activity->instance=NULL;
}
void voa_probe_setup(ANativeActivity *activity) {
    ANativeActivity_setWindowFormat(activity,WINDOW_FORMAT_RGBA_8888);
    activity->instance=(void*)voaProbeCreate();
    activity->callbacks->onNativeWindowCreated=created;
    activity->callbacks->onNativeWindowResized=resized;
    activity->callbacks->onNativeWindowRedrawNeeded=redraw;
    activity->callbacks->onNativeWindowDestroyed=destroyed;
    activity->callbacks->onDestroy=destroy_activity;
}
void voa_probe_log_frame(uint64_t epoch, int requested, int transferred) {
    __android_log_print(ANDROID_LOG_INFO,"VoaSurfaceProbe",
        "epoch=%llu requested=%d transferred=%d", (unsigned long long)epoch, requested, transferred);
}
void voa_probe_log_failure(const char *message) {
    __android_log_print(ANDROID_LOG_ERROR,"VoaSurfaceProbe","%s",message);
}
