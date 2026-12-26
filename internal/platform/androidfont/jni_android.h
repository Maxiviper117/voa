#pragma once
#include <stdint.h>
#include <stddef.h>
uint8_t *voa_font_shape(uintptr_t env, uintptr_t provider, const uint16_t *text, int count,
                        float size, int bold, int mono, const uint16_t *family, int family_count,
                        const uint16_t *axes, int axes_count, size_t *length);
uint8_t *voa_font_mask(uintptr_t env, uintptr_t provider, uint32_t face, uint32_t glyph,
                       float size, int phase, uint32_t foreground, size_t *length);
