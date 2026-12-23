#ifndef VOA_BLEND_BRIDGE_H
#define VOA_BLEND_BRIDGE_H
#include <SDL3/SDL.h>
#ifdef __cplusplus
extern "C" {
#endif
void *voa_blend_open(int width, int height, int workers);
void voa_blend_close(void *p);
int voa_blend_upload(void *p, int x, int y, int width, int height, const void *pixels);
int voa_blend_begin(void *p);
int voa_blend_draw(void *p, int textured, const SDL_Vertex *v, int n, const int *indices, int count);
int voa_blend_finish(void *p, SDL_Renderer *renderer, SDL_Texture *texture);
#ifdef __cplusplus
}
#endif
#endif
