//go:build blend2d && sdl3gpu

#include "blend_bridge.h"
#include <blend2d/blend2d.h>
#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstring>
#include <new>
#include <unordered_map>
#include <vector>

// Blend2D's fill_mask currently rejects scale/rotation. Cache premultiplied,
// tinted glyph images and use its affine image blitter instead.
struct GlyphKey {
    int x, y, w, h;
    uint32_t rgb;
    bool operator==(const GlyphKey& k) const { return x == k.x && y == k.y && w == k.w && h == k.h && rgb == k.rgb; }
};
struct GlyphHash {
    size_t operator()(const GlyphKey& k) const {
        size_t h = k.rgb;
        for (int v : {k.x, k.y, k.w, k.h}) h = h * 16777619u ^ unsigned(v);
        return h;
    }
};
struct VoaBlend {
    BLImage frame;
    BLContext context;
    std::vector<uint8_t> atlas;
    std::unordered_map<GlyphKey, BLImage, GlyphHash> glyphs;
    size_t glyph_bytes = 0;
    unsigned workers;
    VoaBlend() : atlas(1024 * 1024, 0), workers(1) {}
};
static uint8_t byte(float f) { return uint8_t(std::clamp(int(std::lround(f * 255.0f)), 0, 255)); }
static BLRgba32 color(const SDL_Vertex &v) { return BLRgba32(byte(v.color.r), byte(v.color.g), byte(v.color.b), byte(v.color.a)); }
extern "C" void *voa_blend_open(int w, int h, int workers) {
    VoaBlend *b = new (std::nothrow) VoaBlend();
    if (!b) return nullptr;
    b->workers = unsigned(workers);
    if (b->frame.create(w, h, BL_FORMAT_PRGB32) != BL_SUCCESS) { delete b; return nullptr; }
    return b;
}
extern "C" void voa_blend_close(void *p) { delete static_cast<VoaBlend *>(p); }
extern "C" int voa_blend_upload(void *p, int x, int y, int w, int h, const void *src) {
    auto *b = static_cast<VoaBlend *>(p);
    if (!b || x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > 1024 || y+h > 1024) return -1;
    const uint32_t *pixels = static_cast<const uint32_t *>(src);
    for (int row = 0; row < h; ++row)
        for (int col = 0; col < w; ++col)
            b->atlas[(y+row)*1024+x+col] = uint8_t(pixels[row*w+col] >> 24);
    return 0;
}
extern "C" int voa_blend_begin(void *p) {
    auto *b = static_cast<VoaBlend *>(p);
    BLContextCreateInfo info{};
    info.thread_count = b->workers == 1 ? 0 : b->workers;
    if (b->context.begin(b->frame, info) != BL_SUCCESS) return -1;
    if (b->context.clear_all() != BL_SUCCESS || b->context.set_pattern_quality(BL_PATTERN_QUALITY_NEAREST) != BL_SUCCESS) return -1;
    return 0;
}
static int draw_solids(VoaBlend *b, const SDL_Vertex *v, const int *indices, int count) {
    int pos = 0;
    while (pos < count) {
        int base = indices[pos];
        std::vector<BLPoint> polygon;
        int used = 0;
        if (pos + 6 <= count && indices[pos+1] == base+1 && indices[pos+2] == base+2 && indices[pos+3] == base) {
            for (int k = 0; k < 4; ++k) polygon.emplace_back(v[base+k].position.x, v[base+k].position.y);
            used = 6;
        } else if (pos + 9 <= count && indices[pos+1] == base+1 && indices[pos+2] == base+3) {
            int at = pos;
            do {
                if (at+9 > count || indices[at] != base) return -1;
                int inner = indices[at+1];
                polygon.emplace_back((v[inner].position.x+v[inner+1].position.x)*0.5, (v[inner].position.y+v[inner+1].position.y)*0.5);
                at += 9;
            } while (indices[at-7] != base+1 && at < count);
            if (indices[at-7] != base+1) return -1;
            used = at-pos;
        } else return -1;
        if (b->context.fill_polygon(polygon.data(), polygon.size(), color(v[base])) != BL_SUCCESS) return -1;
        pos += used;
    }
    return 0;
}
static BLImage *glyph(VoaBlend *b, const GlyphKey &k) {
    auto found = b->glyphs.find(k);
    if (found != b->glyphs.end()) return &found->second;
    // Bound recolor and clipped-glyph variants; Blend2D retains any images
    // already queued by an asynchronous context.
    size_t bytes = size_t(k.w) * size_t(k.h) * 4;
    if (b->glyphs.size() >= 4096 || b->glyph_bytes + bytes > 32u * 1024u * 1024u) {
        b->glyphs.clear();
        b->glyph_bytes = 0;
    }
    BLImage image;
    if (image.create(k.w, k.h, BL_FORMAT_PRGB32) != BL_SUCCESS) return nullptr;
    BLImageData data{};
    if (image.make_mutable(&data) != BL_SUCCESS) return nullptr;
    int r = (k.rgb >> 16)&255, g = (k.rgb >> 8)&255, bl = k.rgb&255;
    for (int y=0; y<k.h; ++y) {
        auto *row = reinterpret_cast<uint32_t *>(static_cast<uint8_t *>(data.pixel_data) + y*data.stride);
        for (int x=0; x<k.w; ++x) {
            unsigned a = b->atlas[(k.y+y)*1024+k.x+x];
            row[x] = (a<<24) | (((r*a+127)/255)<<16) | (((g*a+127)/255)<<8) | ((bl*a+127)/255);
        }
    }
    b->glyph_bytes += bytes;
    return &b->glyphs.emplace(k, std::move(image)).first->second;
}
static int draw_text(VoaBlend *b, const SDL_Vertex *v, const int *idx, int count) {
    if (count % 6) return -1;
    for (int at=0; at<count; at+=6) {
        const auto &a=v[idx[at]], &c=v[idx[at+1]], &corner=v[idx[at+2]], &d=v[idx[at+5]];
        auto stable = [](double x) { double n=std::round(x); return std::abs(x-n)<0.001 ? n : x; };
        double u0=stable(a.tex_coord.x*1024.0), v0=stable(a.tex_coord.y*1024.0);
        double u1=stable(c.tex_coord.x*1024.0), v1=stable(d.tex_coord.y*1024.0);
        int x=int(std::floor(u0)), y=int(std::floor(v0));
        int w=int(std::ceil(u1))-x, h=int(std::ceil(v1))-y;
        if (u1<=u0 || v1<=v0 || w<=0 || h<=0 || x<0 || y<0 || x+w>1024 || y+h>1024) return -1;
        uint32_t rgb = (uint32_t(byte(a.color.r))<<16) | (uint32_t(byte(a.color.g))<<8) | byte(a.color.b);
        BLImage *img = glyph(b, GlyphKey{x,y,w,h,rgb});
        if (!img) return -1;
        double xx=(c.position.x-a.position.x)/(u1-u0), xy=(c.position.y-a.position.y)/(u1-u0);
        double yx=(d.position.x-a.position.x)/(v1-v0), yy=(d.position.y-a.position.y)/(v1-v0);
        if (std::abs(xx*yy-xy*yx) < 1e-12) continue;
        BLMatrix2D matrix(xx, xy, yx, yy, a.position.x-xx*(u0-x)-yx*(v0-y), a.position.y-xy*(u0-x)-yy*(v0-y));
        if (b->context.set_global_alpha(a.color.a) != BL_SUCCESS) return -1;
        if (u0 == x && v0 == y && u1 == x+w && v1 == y+h) {
            if (b->context.set_transform(matrix) != BL_SUCCESS || b->context.blit_image(BLPoint(0,0), *img) != BL_SUCCESS ||
                b->context.reset_transform() != BL_SUCCESS) return -1;
        } else {
            // Clip fractional atlas edges by filling the transformed quad;
            // Blend2D's rectangular clip is only axis-aligned after rotation.
            BLPattern pattern(*img, BL_EXTEND_MODE_PAD, matrix);
            BLPoint quad[]={{a.position.x,a.position.y},{c.position.x,c.position.y},
                            {corner.position.x,corner.position.y},{d.position.x,d.position.y}};
            if (b->context.fill_polygon(quad, 4, pattern) != BL_SUCCESS) return -1;
        }
        if (b->context.set_global_alpha(1) != BL_SUCCESS) return -1;
    }
    return 0;
}
extern "C" int voa_blend_draw(void *p, int textured, const SDL_Vertex *v, int n, const int *idx, int count) {
    for (int i=0; i<count; ++i) if (idx[i]<0 || idx[i]>=n) return -1;
    auto *b = static_cast<VoaBlend *>(p);
    return textured ? draw_text(b, v, idx, count) : draw_solids(b, v, idx, count);
}
extern "C" int voa_blend_finish(void *p, SDL_Renderer *renderer, SDL_Texture *texture, VoaBlendTimings *timings) {
    auto *b=static_cast<VoaBlend *>(p);
    Uint64 start = SDL_GetPerformanceCounter();
    if (b->context.end() != BL_SUCCESS) return -1;
    Uint64 now = SDL_GetPerformanceCounter();
    timings->end = now - start;
    start = now;
    BLImageData data{};
    if (b->frame.get_data(&data) != BL_SUCCESS || !SDL_SetTextureBlendMode(texture, SDL_BLENDMODE_NONE) ||
        !SDL_UpdateTexture(texture, nullptr, data.pixel_data, int(data.stride))) return -1;
    now = SDL_GetPerformanceCounter();
    timings->upload = now - start;
    start = now;
    if (!SDL_RenderClear(renderer) || !SDL_RenderTexture(renderer, texture, nullptr, nullptr)) return -1;
    now = SDL_GetPerformanceCounter();
    timings->draw = now - start;
    start = now;
    if (!SDL_FlushRenderer(renderer)) return -1;
    timings->flush = SDL_GetPerformanceCounter() - start;
    return 0;
}
