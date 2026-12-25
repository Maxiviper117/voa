#ifndef VOA_NATIVE_GEOMETRY_H
#define VOA_NATIVE_GEOMETRY_H
#include <stdint.h>
/* Renderer-neutral geometry used by native CPU and Vulkan. The optional
   legacy SDL3 bridge retains its float ABI during the transition. */
#ifndef VOA_SDL3_GPU
typedef struct { int x,y,w,h; } NativeRect;
typedef struct { float x,y; } FPoint;
typedef uint8_t ColorChannel;
typedef struct { ColorChannel r,g,b,a; } VertexColor;
typedef struct { FPoint position; VertexColor color; FPoint tex_coord; } GPUVertex;
enum { channelMax=255 };
#endif
#endif
