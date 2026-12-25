#ifndef VOA_ANDROID_SURFACE_PROBE_H
#define VOA_ANDROID_SURFACE_PROBE_H
#include <android/native_activity.h>
#include <stdint.h>
void voa_probe_setup(ANativeActivity *activity);
void voa_probe_log_frame(uint64_t epoch, int requested, int transferred);
void voa_probe_log_failure(const char *message);
#endif
