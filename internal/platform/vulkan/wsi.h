#ifndef VOA_VULKAN_WSI_H
#define VOA_VULKAN_WSI_H
#include <stdint.h>
typedef struct VoaVulkan VoaVulkan;
// The native connection/instance and window are borrowed from the window owner.
// Only an explicit headless fixture may select a software Vulkan implementation.
typedef struct {
    uintptr_t connection, window,presentHook,presentContext;
    int headless, validation, readback,nativeKind,verifySoftware;
} VoaVulkanSurface;
typedef struct {
    uint32_t width,height,format,viewFormat,deviceType,generations;
    uint64_t submitted,presented,atlasUploads,atlasBytes,geometryBytes,dynamicBytes,stagingBytes;
    uint32_t validationErrors;
    char device[256];
} VoaVulkanStats;
enum { VOA_VK_FAILED=-1, VOA_VK_DEFERRED=0, VOA_VK_PRESENTED=1 };
VoaVulkan *voa_vk_open(VoaVulkanSurface surface,char *error,uint32_t errorSize);
uint32_t voa_vk_close(VoaVulkan *v);
const char *voa_vk_error(VoaVulkan *v);
VoaVulkanStats voa_vk_stats(VoaVulkan *v);
typedef struct {float x,y,r,g,b,a,u,v,mask;} VoaVulkanVertex;
typedef struct {uint32_t first,count,x,y,width,height,dynamic;float cx,cy,cs,sn,dx,dy,opacity;} VoaVulkanBatch;
typedef struct {uint64_t revision;uint32_t x,y,width,height;} VoaVulkanAtlasChange;
// Owner-thread-only GPU solid and atlas-masked triangles, ordered and clipped. Input is copied before
// return. A deferred frame never publishes a new scene.
int voa_vk_draw(VoaVulkan *v,uint32_t width,uint32_t height,float r,float g,float b,
    const VoaVulkanVertex *vertices,uint32_t vertexCount,uint64_t geometryRevision,const VoaVulkanVertex *dynamic,uint32_t dynamicCount,const VoaVulkanBatch *batches,uint32_t batchCount,const uint8_t *atlas,uint64_t atlasRevision,uint64_t atlasBase,const VoaVulkanAtlasChange *changes,uint32_t changeCount,int capture);
// Test-only readback: bytes from the most recently submitted target, in its
// native RGBA/BGRA order. Returns deferred until the submission fence signals.
int voa_vk_read(VoaVulkan *v,uint8_t *bytes,uint32_t size);
#endif
