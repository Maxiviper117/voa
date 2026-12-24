#ifndef VOA_GPU_RASTER_H
#define VOA_GPU_RASTER_H
#include <stdint.h>
#include <stddef.h>

typedef struct voa_gpu voa_gpu;
voa_gpu *voa_gpu_open(int w, int h, int max_edges, const char *flatten, const char *rows, const char *raster, char *err, int err_cap);
void voa_gpu_close(voa_gpu *gpu);
int voa_gpu_render(voa_gpu *gpu, const void *commands, size_t commands_len, const uint32_t *draws, size_t draws_len,
    const uint32_t *tiles, size_t tiles_len, const uint32_t *indices, size_t indices_len,
    unsigned int n, unsigned int row_count, unsigned int max_rows, unsigned int bg, char *err, int err_cap);
int voa_gpu_read(voa_gpu *gpu, uint32_t *pixels, size_t n, char *err, int err_cap);
const char *voa_gpu_renderer(voa_gpu *gpu);
const char *voa_gpu_version(voa_gpu *gpu);
unsigned int voa_gpu_texture(voa_gpu *gpu);
int voa_gpu_owner(voa_gpu *gpu);
int voa_glyph_upload(voa_gpu *g,const void *curves,size_t curves_len,const void *glyphs,size_t glyphs_len,
    const void *bands,size_t bands_len,const void *indices,size_t indices_len,char *err,int cap);
int voa_glyph_lut_upload(voa_gpu *g,const void *lut,size_t len,char *err,int cap);
int voa_glyph_render(voa_gpu *g,const void *instances,size_t instances_len,const void *tiles,size_t tiles_len,
    const void *references,size_t references_len,unsigned int bg,unsigned int linear,char *err,int cap);
#endif
