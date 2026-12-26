//go:build !android && ((!nativeonly && (blend2d && sdl3gpu)) && (linux || (windows && amd64)))

#include "blend_bridge.h"
#include <blend2d/blend2d.h>
#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstring>
#include <cstdio>
#include <cstdlib>
#include <new>
#include <limits>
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
// A command is an immutable primitive, stored in painter order. Exact byte
// comparisons avoid a hash collision turning into stale pixels.
struct TileCommand {
    bool textured;
    std::vector<SDL_Vertex> vertices;
    std::vector<int> indices;
    float x0, y0, x1, y1;
    bool intersects(int x, int y, int w, int h) const {
        return x0 < x+w && x1 > x && y0 < y+h && y1 > y;
    }
    bool operator==(const TileCommand &o) const {
        return textured == o.textured && indices == o.indices && vertices.size() == o.vertices.size() &&
            std::memcmp(vertices.data(), o.vertices.data(), vertices.size()*sizeof(SDL_Vertex)) == 0;
    }
};
struct VoaBlend {
    BLImage frame, scratch;
    BLContext context;
    std::vector<uint8_t> atlas;
    std::unordered_map<GlyphKey, BLImage, GlyphHash> glyphs;
    size_t glyph_bytes = 0;
    unsigned workers;
    bool tiled = false, verify = false, valid = false, direct = false;
    int full_threshold = 70;
    int width = 0, height = 0;
    std::vector<TileCommand> previous, current;
    size_t current_count = 0;
    VoaBlend() : atlas(1024 * 1024, 0), workers(1) {}
};
static uint8_t byte(float f) { return uint8_t(std::clamp(int(std::lround(f * 255.0f)), 0, 255)); }
static BLRgba32 color(const SDL_Vertex &v) { return BLRgba32(byte(v.color.r), byte(v.color.g), byte(v.color.b), byte(v.color.a)); }
extern "C" void *voa_blend_open(int w, int h, int workers) {
    VoaBlend *b = new (std::nothrow) VoaBlend();
    if (!b) return nullptr;
    const char *direct = std::getenv("VOA_TILE_DIRECT");
    b->direct = direct && std::strcmp(direct,"1") == 0;
    const char *threshold = std::getenv("VOA_TILE_FULL_THRESHOLD");
    if (threshold) {
        char *end=nullptr; long v=std::strtol(threshold,&end,10);
        if (end!=threshold && *end=='\0' && v>=0 && v<=100) b->full_threshold=int(v);
    }
    b->workers = unsigned(workers);
    b->width = w; b->height = h;
    if (b->frame.create(w, h, BL_FORMAT_PRGB32) != BL_SUCCESS) { delete b; return nullptr; }
    return b;
}
extern "C" void voa_blend_set_tiled(void *p, int verify) { auto *b = static_cast<VoaBlend *>(p); b->tiled = true; b->verify = verify != 0; }
extern "C" void voa_blend_close(void *p) { delete static_cast<VoaBlend *>(p); }
extern "C" int voa_blend_upload(void *p, int x, int y, int w, int h, const void *src) {
    auto *b = static_cast<VoaBlend *>(p);
    if (!b || x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > 1024 || y+h > 1024) return -1;
    // Atlas coordinates may be reused; invalidate both tinted glyphs and the
    // retained frame before new mask data becomes visible.
    b->glyphs.clear(); b->glyph_bytes = 0; b->valid = false;
    const uint32_t *pixels = static_cast<const uint32_t *>(src);
    for (int row = 0; row < h; ++row)
        for (int col = 0; col < w; ++col)
            b->atlas[(y+row)*1024+x+col] = uint8_t(pixels[row*w+col] >> 24);
    return 0;
}
extern "C" int voa_blend_begin(void *p) {
    auto *b = static_cast<VoaBlend *>(p);
    if (b->tiled) { b->current_count = 0; return 0; }
    BLContextCreateInfo info{};
    info.thread_count = b->workers == 1 ? 0 : b->workers;
    if (b->context.begin(b->frame, info) != BL_SUCCESS) return -1;
    if (b->context.clear_all() != BL_SUCCESS || b->context.set_pattern_quality(BL_PATTERN_QUALITY_NEAREST) != BL_SUCCESS) return -1;
    return 0;
}
// Three coverage strips per edge and an optional interior triangle.
// Decode the same primitive boundaries for full and tiled rasterization.
static int border_size(const int *idx, int count, int &stride) {
    if (count < 18 || idx[1]!=idx[0]+1 || idx[2]!=idx[0]+4) return 0;
    stride = count>=21 && idx[18]==idx[0]+3 && idx[19]==idx[2]+3 ? 21 : 18;
    for (int at=0; at<=count-stride; at+=stride) {
        const int *p=idx+at;
        if (p[0]!=idx[0]+4*(at/stride) || p[1]!=p[0]+1 ||
            p[7]!=p[0]+2 || p[13]!=p[0]+3) return -1;
        if (p[2]==idx[0]) return at+stride;
        if (p[2]!=p[0]+4) return -1;
    }
    return -1;
}

static int draw_border(VoaBlend *b, const SDL_Vertex *v, const int *idx, int size, int stride) {
    std::vector<BLPoint> outer, inner;
    outer.reserve(size/stride);
    inner.reserve(size/stride);
    auto midpoint = [](const SDL_Vertex &a, const SDL_Vertex &b) {
        return BLPoint((a.position.x+b.position.x)*0.5, (a.position.y+b.position.y)*0.5);
    };
    for (int i=0;i<size;i+=stride) {
        const auto *p=v+idx[i];
        outer.push_back(midpoint(p[0],p[1]));
        inner.push_back(midpoint(p[2],p[3]));
    }
    auto stroke=color(v[idx[1]]);
    if (stride==21) {
        // Composite the shared inner edge once to avoid a translucent seam.
        if (b->context.fill_polygon(outer.data(),outer.size(),stroke)!=BL_SUCCESS) return -1;
        return b->context.fill_polygon(inner.data(),inner.size(),color(v[idx[13]]))==BL_SUCCESS ? 0 : -1;
    }
    BLPath ring;
    std::reverse(inner.begin(),inner.end());
    if (ring.add_polygon(outer.data(),outer.size())!=BL_SUCCESS ||
        ring.add_polygon(inner.data(),inner.size())!=BL_SUCCESS) return -1;
    return b->context.fill_path(ring,stroke)==BL_SUCCESS ? 0 : -1;
}
static int draw_solids(VoaBlend *b, const SDL_Vertex *v, const int *indices, int count) {
    int pos = 0;
    while (pos < count) {
        int base = indices[pos];
        std::vector<BLPoint> polygon;
        int used = 0;
        if (pos + 6 <= count && indices[pos+1] == base+1 && indices[pos+2] == base+2 && indices[pos+3] == base) {
            const auto &p0=v[base].position,&p1=v[base+1].position,&p2=v[base+2].position,&p3=v[base+3].position;
            // Coverage runs are pixel-aligned, including partially covered
            // pixels. Blend2D can source-over the constant-alpha rectangle
            // directly, without allocating polygon points or resampling.
            bool rect=p0.y==p1.y && p1.x==p2.x && p2.y==p3.y && p3.x==p0.x &&
                p0.x<p1.x && p0.y<p3.y && std::floor(p0.x)==p0.x && std::floor(p0.y)==p0.y &&
                std::floor(p1.x)==p1.x && std::floor(p3.y)==p3.y && p0.x>=0 && p0.y>=0 &&
                p1.x<=b->width && p3.y<=b->height;
            if (rect) {
                BLRectI r(int(p0.x),int(p0.y),int(p1.x-p0.x),int(p3.y-p0.y));
                if (b->context.fill_rect(r,color(v[base]))!=BL_SUCCESS) return -1;
                pos+=6;continue;
            }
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
        } else {
            int stride=0;
            used=border_size(indices+pos,count-pos,stride);
            if (used<=0 || draw_border(b,v,indices+pos,used,stride)) return -1;
            pos+=used;
            continue;
        }
        // Fractional/rotated legacy geometry retains the polygon path.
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
static int record_command(VoaBlend *b, bool textured, const SDL_Vertex *v, const int *idx, int count) {
    int lo = idx[0], hi = idx[0];
    for (int i=1; i<count; ++i) { lo=std::min(lo,idx[i]); hi=std::max(hi,idx[i]); }
    if (b->current_count == b->current.size()) b->current.emplace_back();
    TileCommand &c = b->current[b->current_count++]; c.textured = textured;
    c.vertices.assign(v+lo, v+hi+1);
    // Group tags only establish primitive boundaries; they do not affect
    // the pixels. Ignore solid UVs in retained equality so inserting an
    // earlier shape cannot dirty otherwise identical later commands.
    if (!textured) for (auto &vert:c.vertices) vert.tex_coord={0,0};
    c.indices.clear(); c.indices.reserve(count);
    c.x0 = c.y0 = std::numeric_limits<float>::infinity();
    c.x1 = c.y1 = -std::numeric_limits<float>::infinity();
    for (int i=0; i<count; ++i) {
        c.indices.push_back(idx[i]-lo);
        const auto &p = v[idx[i]].position;
        if (!std::isfinite(p.x) || !std::isfinite(p.y)) return -1;
        c.x0=std::min(c.x0,p.x); c.y0=std::min(c.y0,p.y);
        c.x1=std::max(c.x1,p.x); c.y1=std::max(c.y1,p.y);
    }
    // Include antialiased edges and conservative rounding at tile boundaries.
    c.x0-=2; c.y0-=2; c.x1+=2; c.y1+=2;
    return 0;
}
extern "C" int voa_blend_draw(void *p, int textured, const SDL_Vertex *v, int n, const int *idx, int count) {
    for (int i=0; i<count; ++i) if (idx[i]<0 || idx[i]>=n) return -1;
    auto *b = static_cast<VoaBlend *>(p);
    if (!b->tiled) return textured ? draw_text(b, v, idx, count) : draw_solids(b, v, idx, count);
    int at = 0;
    while (at < count) {
        int size = 0, base = idx[at];
        if (textured) size = 6;
        else if (at+6 <= count && idx[at+1] == base+1 && idx[at+2] == base+2 && idx[at+3] == base) {
            size=6;
            // Untextured coverage quads carry a stable per-shape group in
            // their unused UVs. Retain the whole shape as one tiled command,
            // preserving draw order without thousands of tiny dirty entries.
            if (v[base].tex_coord.y==1.0f) {
                float group=v[base].tex_coord.x;
                while (at+size+6<=count) {
                    const int *p=idx+at+size;
                    int start=p[0];
                    if (p[1]!=start+1 || p[2]!=start+2 || p[3]!=start ||
                        v[start].tex_coord.y!=1.0f || v[start].tex_coord.x!=group) break;
                    size+=6;
                }
            }
        }
        else if (at+9 <= count && idx[at+1] == base+1 && idx[at+2] == base+3) {
            int next=at;
            do { if (next+9 > count || idx[next] != base) return -1; next+=9; }
            while (idx[next-7] != base+1 && next < count);
            if (idx[next-7] != base+1) return -1;
            size=next-at;
        } else {
            int stride=0;
            size=border_size(idx+at,count-at,stride);
            if (size<=0) return -1;
        }
        if (at+size>count || record_command(b,textured != 0,v,idx+at,size)) return -1;
        at+=size;
    }
    return 0;
}
static int replay(VoaBlend *b, const TileCommand &c) {
    return c.textured ? draw_text(b,c.vertices.data(),c.indices.data(),int(c.indices.size())) :
        draw_solids(b,c.vertices.data(),c.indices.data(),int(c.indices.size()));
}
// Direct fills are limited to a trailing run of opaque integer quads. Applying
// them after Blend2D's join therefore preserves painter order without a flush
// between operations. All other commands use the original renderer.
static bool direct_rect(const TileCommand &c, SDL_Rect &r, uint32_t &pixel) {
    if (c.textured || c.indices.size()!=6 || c.vertices.size()!=4 || c.indices[0]!=0 ||
        c.indices[1]!=1 || c.indices[2]!=2 || c.indices[3]!=0 || c.indices[4]!=2 || c.indices[5]!=3) return false;
    const auto &v=c.vertices;
    double x0=v[0].position.x, y0=v[0].position.y, x1=v[2].position.x, y1=v[2].position.y;
    if (v[0].color.a!=1 || x0!=v[3].position.x || x1!=v[1].position.x || y0!=v[1].position.y || y1!=v[3].position.y ||
        x0>=x1 || y0>=y1 || std::floor(x0)!=x0 || std::floor(y0)!=y0 || std::floor(x1)!=x1 || std::floor(y1)!=y1 ||
        x0 < -10000000 || y0 < -10000000 || x1 > 10000000 || y1 > 10000000) return false;
    r=SDL_Rect{int(x0),int(y0),int(x1-x0),int(y1-y0)};
    pixel=0xff000000u | (uint32_t(byte(v[0].color.r))<<16) | (uint32_t(byte(v[0].color.g))<<8) | byte(v[0].color.b);
    return true;
}
static int paint_tiles(VoaBlend *b, std::vector<SDL_Rect> &dirty, VoaBlendTimings *timings) {
    const int tile=64, halo=8;
    Uint64 start=SDL_GetPerformanceCounter();
    int cols=(b->width+tile-1)/tile, rows=(b->height+tile-1)/tile;
    std::vector<std::vector<size_t>> before(size_t(cols)*rows), after(size_t(cols)*rows);
    auto bin = [&](const std::vector<TileCommand> &commands, std::vector<std::vector<size_t>> &bins) {
        for (size_t i=0;i<commands.size();++i) {
            const auto &c=commands[i];
            // Clamp before converting to int, including offscreen geometry.
            int x0=int(std::floor(std::clamp(double(c.x0),0.0,double(b->width))/tile));
            int y0=int(std::floor(std::clamp(double(c.y0),0.0,double(b->height))/tile));
            int x1=int(std::ceil(std::clamp(double(c.x1),0.0,double(b->width))/tile));
            int y1=int(std::ceil(std::clamp(double(c.y1),0.0,double(b->height))/tile));
            for (int y=y0;y<y1;++y) for (int x=x0;x<x1;++x) bins[size_t(y)*cols+x].push_back(i);
        }
    };
    if (b->valid) bin(b->previous,before);
    bin(b->current,after);
    for (int y=0;y<rows;++y) for (int x=0;x<cols;++x) {
        SDL_Rect r{x*tile,y*tile,std::min(tile,b->width-x*tile),std::min(tile,b->height-y*tile)};
        auto &a=before[size_t(y)*cols+x]; auto &c=after[size_t(y)*cols+x];
        bool same=b->valid && a.size()==c.size();
        for (size_t i=0;same && i<a.size();++i) same=b->previous[a[i]]==b->current[c[i]];
        if (!same) dirty.push_back(r);
    }
    timings->damage=SDL_GetPerformanceCounter()-start;
    if (dirty.empty()) return 0;
    BLContextCreateInfo info{}; info.thread_count=b->workers==1 ? 0 : b->workers;
    int64_t dirty_pixels=0;
    for (const auto &r:dirty) dirty_pixels+=int64_t(r.w)*r.h;
    bool full=!b->valid || (b->full_threshold<100 && dirty_pixels*100 >= int64_t(b->width)*b->height*b->full_threshold);
    timings->full_repaint = full ? 1 : 0;
    if (!full && b->scratch.is_empty() && b->scratch.create(b->width,b->height,BL_FORMAT_PRGB32) != BL_SUCCESS) return -1;
    int x=0,y=0,right=b->width,bottom=b->height;
    if (!full) {
        x=b->width; y=b->height; right=0; bottom=0;
        for (const auto &r:dirty) { x=std::min(x,r.x); y=std::min(y,r.y); right=std::max(right,r.x+r.w); bottom=std::max(bottom,r.y+r.h); }
        x=std::max(0,x-halo); y=std::max(0,y-halo);
        right=std::min(b->width,right+halo); bottom=std::min(b->height,bottom+halo);
    }
    BLImage &target=full ? b->frame : b->scratch;
    start=SDL_GetPerformanceCounter();
    if (b->context.begin(target,info) != BL_SUCCESS || b->context.set_pattern_quality(BL_PATTERN_QUALITY_NEAREST) != BL_SUCCESS ||
        b->context.clip_to_rect(BLRectI(x,y,right-x,bottom-y)) != BL_SUCCESS || b->context.clear_rect(BLRectI(x,y,right-x,bottom-y)) != BL_SUCCESS) return -1;
    size_t suffix=b->current.size();
    if (b->direct) {
        SDL_Rect r{}; uint32_t pixel=0;
        while (suffix>0 && direct_rect(b->current[suffix-1],r,pixel)) --suffix;
    }
    for (size_t i=0;i<suffix;++i) {
        const auto &c=b->current[i];
        if (c.intersects(x,y,right-x,bottom-y) && replay(b,c)) return -1;
    }
    timings->replay=SDL_GetPerformanceCounter()-start;
    start=SDL_GetPerformanceCounter();
    if (b->context.end() != BL_SUCCESS) return -1;
    timings->join=SDL_GetPerformanceCounter()-start;
    start=SDL_GetPerformanceCounter();
    if (suffix<b->current.size()) {
        BLImageData pixels{};
        if (target.make_mutable(&pixels) != BL_SUCCESS) return -1;
        for (size_t i=suffix;i<b->current.size();++i) {
            SDL_Rect r{}; uint32_t pixel=0;
            if (!direct_rect(b->current[i],r,pixel)) return -1;
            int left=std::max(x,r.x), top=std::max(y,r.y);
            int rgt=std::min(right,r.x+r.w), bot=std::min(bottom,r.y+r.h);
            if (left>=rgt || top>=bot) continue;
            for (int row=top;row<bot;++row) {
                auto *dst=reinterpret_cast<uint32_t *>(static_cast<uint8_t *>(pixels.pixel_data)+row*pixels.stride);
                std::fill(dst+left,dst+rgt,pixel);
            }
            ++timings->direct_rects;
        }
    }
    if (!full) {
        BLImageData src{},dst{};
        if (b->scratch.get_data(&src) != BL_SUCCESS || b->frame.make_mutable(&dst) != BL_SUCCESS) return -1;
        for (const auto &r:dirty) for (int row=0;row<r.h;++row)
            std::memcpy(static_cast<uint8_t *>(dst.pixel_data)+(r.y+row)*dst.stride+r.x*4,
                        static_cast<uint8_t *>(src.pixel_data)+(r.y+row)*src.stride+r.x*4,size_t(r.w)*4);
    }
    timings->copy=SDL_GetPerformanceCounter()-start;
    return 0;
}
static int verify_full(VoaBlend *b) {
    BLImage reference;
    if (reference.create(b->width,b->height,BL_FORMAT_PRGB32) != BL_SUCCESS) return -1;
    if (b->context.begin(reference) != BL_SUCCESS || b->context.clear_all() != BL_SUCCESS ||
        b->context.set_pattern_quality(BL_PATTERN_QUALITY_NEAREST) != BL_SUCCESS) return -1;
    for (const auto &c:b->current) if (replay(b,c)) return -1;
    if (b->context.end() != BL_SUCCESS) return -1;
    BLImageData a{},r{};
    if (b->frame.get_data(&a) != BL_SUCCESS || reference.get_data(&r) != BL_SUCCESS) return -1;
    for (int y=0; y<b->height; ++y)
        if (std::memcmp(static_cast<uint8_t *>(a.pixel_data)+y*a.stride,static_cast<uint8_t *>(r.pixel_data)+y*r.stride,size_t(b->width)*4)) {
            auto *aa = reinterpret_cast<uint32_t *>(static_cast<uint8_t *>(a.pixel_data)+y*a.stride);
            auto *rr = reinterpret_cast<uint32_t *>(static_cast<uint8_t *>(r.pixel_data)+y*r.stride);
            for (int x=0;x<b->width;++x) if (aa[x]!=rr[x]) { std::fprintf(stderr,"tile mismatch at %d,%d: %08x != %08x\n",x,y,aa[x],rr[x]); break; }
            return -1;
        }
    return 0;
}
extern "C" int voa_blend_finish(void *p, SDL_Renderer *renderer, SDL_Texture *texture, VoaBlendTimings *timings) {
    auto *b=static_cast<VoaBlend *>(p);
    Uint64 start = SDL_GetPerformanceCounter();
    std::vector<SDL_Rect> dirty;
    if (b->tiled) {
        b->current.resize(b->current_count);
        if (paint_tiles(b,dirty,timings)) { std::fprintf(stderr,"tile paint failed\n"); b->valid=false; return -1; }
        if (b->verify && verify_full(b)) { b->valid=false; return -1; }
    } else if (b->context.end() != BL_SUCCESS) return -1;
    Uint64 now = SDL_GetPerformanceCounter();
    timings->end = now - start;
    start = now;
    BLImageData data{};
    if (b->frame.get_data(&data) != BL_SUCCESS || !SDL_SetTextureBlendMode(texture, SDL_BLENDMODE_NONE)) return -1;
    if (b->tiled) {
        for (const auto &r:dirty) {
            auto *pixels=static_cast<uint8_t *>(data.pixel_data)+r.y*data.stride+r.x*4;
            if (!SDL_UpdateTexture(texture,&r,pixels,int(data.stride))) { b->valid=false; return -1; }
            timings->dirty_pixels += r.w*r.h; timings->upload_bytes += r.w*r.h*4; ++timings->dirty_tiles;
        }
        b->previous.swap(b->current); b->valid=true;
    } else {
        if (!SDL_UpdateTexture(texture, nullptr, data.pixel_data, int(data.stride))) return -1;
        timings->dirty_pixels=b->width*b->height; timings->upload_bytes=timings->dirty_pixels*4;
    }
    now = SDL_GetPerformanceCounter(); timings->upload = now - start; start = now;
    if (!SDL_RenderClear(renderer) || !SDL_RenderTexture(renderer, texture, nullptr, nullptr)) return -1;
    now = SDL_GetPerformanceCounter(); timings->draw = now - start; start = now;
    if (!SDL_FlushRenderer(renderer)) return -1;
    timings->flush = SDL_GetPerformanceCounter() - start;
    return 0;
}
