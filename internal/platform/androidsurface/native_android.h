#ifndef VOA_ANDROID_NATIVE_WINDOW_H
#define VOA_ANDROID_NATIVE_WINDOW_H
#include <stdint.h>
uintptr_t voa_android_from_surface(uintptr_t env, uintptr_t surface);
void voa_android_acquire(uintptr_t window);
void voa_android_release(uintptr_t window);
enum { VOA_ANDROID_OK=1, VOA_ANDROID_DEFERRED=0, VOA_ANDROID_INVALID=-1, VOA_ANDROID_POST_FAILED=-2 };
int voa_android_present(uintptr_t window, const uint32_t *src, int w, int h,
                        int left, int top, int right, int bottom, int *copied);
#endif
