#ifndef VOA_ANDROID_PIXELS_H
#define VOA_ANDROID_PIXELS_H
#include <stdint.h>
#include <stddef.h>

/*
 * Android RGBA/RGBX is byte-ordered R,G,B,A. Voa's opaque uint32_t
 * pixels are numeric AARRGGBB. Android supported ABIs are little-endian.
 * Writes are limited to the compositor's expanded dirty rectangle,
 * including nontrivial stride, and force opaque alpha.
 */
static inline int voa_android_copy_rgba(
    const uint32_t *src, int w, int h, uint32_t *dst, int stride,
    int left, int top, int right, int bottom) {
    if (!src || !dst || w < 1 || h < 1 || w > 16384 || h > 16384 ||
        (int64_t)w*h > (32 << 20) || stride < w ||
        (size_t)stride > SIZE_MAX / sizeof(uint32_t) / (size_t)h ||
        left < 0 || top < 0 || right > w || bottom > h ||
        right <= left || bottom <= top) return 0;
    for (int y = top; y < bottom; ++y) {
        const uint32_t *s = src + (size_t)y*w + left;
        uint32_t *d = dst + (size_t)y*stride + left;
        for (int x = left; x < right; ++x, ++s, ++d) {
            uint32_t p = *s;
            *d = 0xff000000u | ((p & 0xffu) << 16) |
                  (p & 0x0000ff00u) | ((p >> 16) & 0xffu);
        }
    }
    return (right-left)*(bottom-top);
}
#endif
