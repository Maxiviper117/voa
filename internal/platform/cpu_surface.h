#ifndef VOA_CPU_SURFACE_H
#define VOA_CPU_SURFACE_H
#include <stdint.h>
typedef struct VoaCPUSurface VoaCPUSurface;
typedef struct { int x,y,w,h; } VoaDamage;
VoaCPUSurface *voa_cpu_open(void *window);
VoaCPUSurface *voa_cpu_open_handle(uintptr_t window, const char *display);
const char *voa_cpu_name(VoaCPUSurface *s);
int voa_cpu_size(VoaCPUSurface *s,int *w,int *h);
int voa_cpu_submit(VoaCPUSurface *s,const uint32_t *pixels,int w,int h,const VoaDamage *rects,int count);
int voa_cpu_read(VoaCPUSurface *s,uint32_t *pixels,int w,int h);
void voa_cpu_close(VoaCPUSurface *s);
#endif
