//go:build nativevulkan && (linux || (windows && amd64))

#include "wsi.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdatomic.h>
#include <stddef.h>
#include <math.h>
#include "solid_spv.h"
#define VK_NO_PROTOTYPES
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#define VK_USE_PLATFORM_WIN32_KHR
#else
#include <dlfcn.h>
#include <xcb/xcb.h>
#define VK_USE_PLATFORM_XCB_KHR
#define VK_USE_PLATFORM_WAYLAND_KHR
struct wl_display;struct wl_surface;
#endif
#include <vulkan/vulkan.h>

#define INSTANCE_FUNCTIONS(X) \
 X(DestroyInstance) X(DestroySurfaceKHR) X(EnumeratePhysicalDevices) \
 X(GetPhysicalDeviceProperties) X(GetPhysicalDeviceFeatures2) X(GetPhysicalDeviceMemoryProperties) \
 X(GetPhysicalDeviceQueueFamilyProperties) X(EnumerateDeviceExtensionProperties) \
 X(GetPhysicalDeviceSurfaceSupportKHR) X(GetPhysicalDeviceSurfaceCapabilitiesKHR) \
 X(GetPhysicalDeviceSurfaceFormatsKHR) X(CreateDevice) X(GetDeviceProcAddr)
#define DEVICE_FUNCTIONS(X) \
 X(DestroyDevice) X(GetDeviceQueue) X(CreateSwapchainKHR) X(DestroySwapchainKHR) \
 X(GetSwapchainImagesKHR) X(CreateCommandPool) X(DestroyCommandPool) \
 X(AllocateCommandBuffers) X(ResetCommandBuffer) X(BeginCommandBuffer) X(EndCommandBuffer) \
 X(CreateSemaphore) X(DestroySemaphore) X(CreateFence) X(DestroyFence) \
 X(GetFenceStatus) X(ResetFences) X(WaitForFences) X(AcquireNextImageKHR) \
 X(QueueSubmit) X(QueuePresentKHR) X(DeviceWaitIdle) X(CmdPipelineBarrier) \
 X(CreateImageView) X(DestroyImageView) X(CreateRenderPass) X(DestroyRenderPass) \
 X(CreateFramebuffer) X(DestroyFramebuffer) X(CmdBeginRenderPass) X(CmdEndRenderPass) \
 X(CreateBuffer) X(DestroyBuffer) X(GetBufferMemoryRequirements) X(AllocateMemory) X(FreeMemory) \
 X(BindBufferMemory) X(MapMemory) X(UnmapMemory) X(CreateShaderModule) X(DestroyShaderModule) \
 X(CreatePipelineLayout) X(DestroyPipelineLayout) X(CreateGraphicsPipelines) X(DestroyPipeline) \
 X(CreateImage) X(DestroyImage) X(GetImageMemoryRequirements) X(BindImageMemory) X(CreateSampler) X(DestroySampler) \
 X(CreateDescriptorSetLayout) X(DestroyDescriptorSetLayout) X(CreateDescriptorPool) X(DestroyDescriptorPool) X(AllocateDescriptorSets) X(UpdateDescriptorSets) \
 X(CmdCopyBufferToImage) X(CmdBindDescriptorSets) X(CmdBindPipeline) X(CmdSetViewport) X(CmdSetScissor) X(CmdPushConstants) X(CmdBindVertexBuffers) X(CmdDraw) X(CmdCopyImageToBuffer)
#define DECLARE(name) PFN_vk##name name;
typedef struct {VkBuffer buffer;VkDeviceMemory memory;void *mapped;VkDeviceSize capacity;} Buffer;
typedef struct {
    VkCommandBuffer command;
    VkSemaphore acquire,rendered;
    VkFence acquired,submit,present;
    int acquiring,submitting,presenting;
    Buffer vertices,dynamic,readback,staging;
    uint64_t geometryRevision;uint32_t geometryCount;
    VkImage atlas;VkDeviceMemory atlasMemory;VkImageView atlasView;VkDescriptorSet atlasSet;
    uint64_t atlasRevision;int atlasReady;
    uint32_t readSize;
} Frame;
enum { FRAME_COUNT=2 };
struct VoaVulkan {
#ifdef _WIN32
    HMODULE loader;
#else
    void *loader;
#endif
    PFN_vkGetInstanceProcAddr instanceProc;
    INSTANCE_FUNCTIONS(DECLARE)
    DEVICE_FUNCTIONS(DECLARE)
    PFN_vkDestroyDebugUtilsMessengerEXT destroyDebug;
    VkDebugUtilsMessengerEXT debug;
    VkInstance instance;
    VkSurfaceKHR surface;
    VkPhysicalDevice physical;
    VkDevice device;
    VkQueue queue;
    uint32_t family;
    VkCommandPool pool;
    Frame frames[FRAME_COUNT];
    uint32_t slot;
    VkSwapchainKHR swapchain;
    VkImage *images;
    VkImageView *views;
    VkFramebuffer *framebuffers;
    VkRenderPass pass,capturePass;
    VkPipelineLayout layout;VkPipeline pipeline;
    VkDescriptorSetLayout descriptors;VkDescriptorPool descriptorPool;VkSampler sampler;
    int readback,captureSupported;int lastSlot;
    uint32_t imageCount;
    VkExtent2D extent,requested;
    VkFormat format;
    int recreate,failed;
    _Atomic uint32_t validationErrors;
    VoaVulkanStats stats;
    char error[256];
    int (*presentHook)(uintptr_t,int);
    uintptr_t presentContext;
};
#undef DECLARE

static int fail(VoaVulkan *v,const char *op,VkResult result){
    snprintf(v->error,sizeof(v->error),"%s (%d)",op,(int)result);
    v->failed=1;
    return VOA_VK_FAILED;
}
#define CHECK(v,call) do {VkResult result=(v)->call;if(result!=VK_SUCCESS)return fail((v),#call,result);} while(0)

static VKAPI_ATTR VkBool32 VKAPI_CALL validation(VkDebugUtilsMessageSeverityFlagBitsEXT severity,
    VkDebugUtilsMessageTypeFlagsEXT type,const VkDebugUtilsMessengerCallbackDataEXT *message,void *user){
    (void)type;
    VoaVulkan *v=user;
    if(severity&VK_DEBUG_UTILS_MESSAGE_SEVERITY_ERROR_BIT_EXT){
        atomic_fetch_add(&v->validationErrors,1);
        fprintf(stderr,"Voa Vulkan validation: %s\n",message->pMessage);
    }
    return VK_FALSE;
}
static void free_buffer(VoaVulkan *v,Buffer *b){
    if(b->mapped)v->UnmapMemory(v->device,b->memory);
    if(b->buffer)v->DestroyBuffer(v->device,b->buffer,NULL);
    if(b->memory)v->FreeMemory(v->device,b->memory,NULL);
    memset(b,0,sizeof(*b));
}
static void destroy_swapchain(VoaVulkan *v){
    if(v->pipeline)v->DestroyPipeline(v->device,v->pipeline,NULL);
    if(v->layout)v->DestroyPipelineLayout(v->device,v->layout,NULL);
    v->pipeline=VK_NULL_HANDLE;v->layout=VK_NULL_HANDLE;
    for(uint32_t i=0;i<v->imageCount;i++){
        if(v->framebuffers&&v->framebuffers[i])v->DestroyFramebuffer(v->device,v->framebuffers[i],NULL);
        if(v->views&&v->views[i])v->DestroyImageView(v->device,v->views[i],NULL);
    }
    free(v->framebuffers);v->framebuffers=NULL;
    free(v->views);v->views=NULL;
    if(v->capturePass)v->DestroyRenderPass(v->device,v->capturePass,NULL);
    v->capturePass=VK_NULL_HANDLE;
    if(v->pass)v->DestroyRenderPass(v->device,v->pass,NULL);
    v->pass=VK_NULL_HANDLE;
    free(v->images);v->images=NULL;v->imageCount=0;v->lastSlot=-1;
    if(v->swapchain)v->DestroySwapchainKHR(v->device,v->swapchain,NULL);
    v->swapchain=VK_NULL_HANDLE;
}
uint32_t voa_vk_close(VoaVulkan *v){
    if(!v)return 0;
    if(v->device){
        // Teardown, never the per-frame or resize path. No native window
        // resource may be destroyed until its submitted GPU work is drained.
        if(v->DeviceWaitIdle)v->DeviceWaitIdle(v->device);
        for(unsigned n=0;n<FRAME_COUNT;n++){
            Frame *f=v->frames+n;
            if(f->acquiring&&v->WaitForFences)
                v->WaitForFences(v->device,1,&f->acquired,VK_TRUE,UINT64_MAX);
            if(f->presenting&&v->WaitForFences)
                v->WaitForFences(v->device,1,&f->present,VK_TRUE,UINT64_MAX);
            free_buffer(v,&f->vertices);free_buffer(v,&f->dynamic);free_buffer(v,&f->readback);free_buffer(v,&f->staging);
            if(f->atlasView)v->DestroyImageView(v->device,f->atlasView,NULL);
            if(f->atlas)v->DestroyImage(v->device,f->atlas,NULL);
            if(f->atlasMemory)v->FreeMemory(v->device,f->atlasMemory,NULL);
            if(f->acquire)v->DestroySemaphore(v->device,f->acquire,NULL);
            if(f->rendered)v->DestroySemaphore(v->device,f->rendered,NULL);
            if(f->acquired)v->DestroyFence(v->device,f->acquired,NULL);
            if(f->submit)v->DestroyFence(v->device,f->submit,NULL);
            if(f->present)v->DestroyFence(v->device,f->present,NULL);
        }
        destroy_swapchain(v);
        if(v->descriptorPool)v->DestroyDescriptorPool(v->device,v->descriptorPool,NULL);
        if(v->sampler)v->DestroySampler(v->device,v->sampler,NULL);
        if(v->descriptors)v->DestroyDescriptorSetLayout(v->device,v->descriptors,NULL);
        if(v->pool)v->DestroyCommandPool(v->device,v->pool,NULL);
        if(v->DestroyDevice)v->DestroyDevice(v->device,NULL);
    }
    if(v->surface&&v->DestroySurfaceKHR)v->DestroySurfaceKHR(v->instance,v->surface,NULL);
    if(v->debug&&v->destroyDebug)v->destroyDebug(v->instance,v->debug,NULL);
    if(v->instance&&v->DestroyInstance)v->DestroyInstance(v->instance,NULL);
#ifdef _WIN32
    if(v->loader)FreeLibrary(v->loader);
#else
    if(v->loader)dlclose(v->loader);
#endif
    uint32_t errors=atomic_load(&v->validationErrors);
    free(v);return errors;
}
static int open_instance(VoaVulkan *v,VoaVulkanSurface s){
#ifdef _WIN32
    v->loader=LoadLibraryExW(L"vulkan-1.dll",NULL,LOAD_LIBRARY_SEARCH_SYSTEM32);
    if(v->loader)v->instanceProc=(PFN_vkGetInstanceProcAddr)(void*)GetProcAddress(v->loader,"vkGetInstanceProcAddr");
    const char *nativeExtension=VK_KHR_WIN32_SURFACE_EXTENSION_NAME;
#else
    v->loader=dlopen("libvulkan.so.1",RTLD_LOCAL|RTLD_NOW);
    if(v->loader)v->instanceProc=(PFN_vkGetInstanceProcAddr)dlsym(v->loader,"vkGetInstanceProcAddr");
    const char *nativeExtension=s.nativeKind==1?VK_KHR_WAYLAND_SURFACE_EXTENSION_NAME:VK_KHR_XCB_SURFACE_EXTENSION_NAME;
#endif
    if(!v->instanceProc)return fail(v,"Vulkan loader unavailable",VK_ERROR_INITIALIZATION_FAILED);
    PFN_vkCreateInstance create=(PFN_vkCreateInstance)v->instanceProc(NULL,"vkCreateInstance");
    if(!create)return fail(v,"vkCreateInstance unavailable",VK_ERROR_INITIALIZATION_FAILED);
    const char *extensions[]={VK_KHR_SURFACE_EXTENSION_NAME,s.headless?VK_EXT_HEADLESS_SURFACE_EXTENSION_NAME:nativeExtension,
        VK_KHR_GET_SURFACE_CAPABILITIES_2_EXTENSION_NAME,VK_EXT_SURFACE_MAINTENANCE_1_EXTENSION_NAME,
        VK_EXT_DEBUG_UTILS_EXTENSION_NAME,VK_EXT_VALIDATION_FEATURES_EXTENSION_NAME};
    const char *layers[]={"VK_LAYER_KHRONOS_validation"};
    VkValidationFeatureEnableEXT sync=VK_VALIDATION_FEATURE_ENABLE_SYNCHRONIZATION_VALIDATION_EXT;
    VkValidationFeaturesEXT features={.sType=VK_STRUCTURE_TYPE_VALIDATION_FEATURES_EXT,.enabledValidationFeatureCount=1,.pEnabledValidationFeatures=&sync};
    VkDebugUtilsMessengerCreateInfoEXT debug={.sType=VK_STRUCTURE_TYPE_DEBUG_UTILS_MESSENGER_CREATE_INFO_EXT,.pNext=&features,
        .messageSeverity=VK_DEBUG_UTILS_MESSAGE_SEVERITY_ERROR_BIT_EXT,
        .messageType=VK_DEBUG_UTILS_MESSAGE_TYPE_GENERAL_BIT_EXT|VK_DEBUG_UTILS_MESSAGE_TYPE_VALIDATION_BIT_EXT|VK_DEBUG_UTILS_MESSAGE_TYPE_PERFORMANCE_BIT_EXT,
        .pfnUserCallback=validation,.pUserData=v};
    VkApplicationInfo app={.sType=VK_STRUCTURE_TYPE_APPLICATION_INFO,.pApplicationName="Voa",.apiVersion=VK_API_VERSION_1_1};
    VkInstanceCreateInfo info={.sType=VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO,.pApplicationInfo=&app,
        .enabledExtensionCount=s.validation?6:4,.ppEnabledExtensionNames=extensions,
        .enabledLayerCount=s.validation?1:0,.ppEnabledLayerNames=layers,.pNext=s.validation?&debug:NULL};
    VkResult result=create(&info,NULL,&v->instance);
    if(result!=VK_SUCCESS)return fail(v,"create Vulkan instance (surface maintenance required)",result);
#define LOAD(name) v->name=(PFN_vk##name)v->instanceProc(v->instance,"vk"#name);if(!v->name)return fail(v,"missing vk"#name,VK_ERROR_INITIALIZATION_FAILED);
    INSTANCE_FUNCTIONS(LOAD)
#undef LOAD
    if(s.validation){
        PFN_vkCreateDebugUtilsMessengerEXT setup=(PFN_vkCreateDebugUtilsMessengerEXT)v->instanceProc(v->instance,"vkCreateDebugUtilsMessengerEXT");
        v->destroyDebug=(PFN_vkDestroyDebugUtilsMessengerEXT)v->instanceProc(v->instance,"vkDestroyDebugUtilsMessengerEXT");
        if(!setup||!v->destroyDebug)return fail(v,"debug messenger unavailable",VK_ERROR_INITIALIZATION_FAILED);
        debug.pNext=NULL;result=setup(v->instance,&debug,NULL,&v->debug);
        if(result!=VK_SUCCESS)return fail(v,"create validation messenger",result);
    }
    if(s.headless){
        PFN_vkCreateHeadlessSurfaceEXT make=(PFN_vkCreateHeadlessSurfaceEXT)v->instanceProc(v->instance,"vkCreateHeadlessSurfaceEXT");
        VkHeadlessSurfaceCreateInfoEXT c={.sType=VK_STRUCTURE_TYPE_HEADLESS_SURFACE_CREATE_INFO_EXT};
        if(!make)return fail(v,"headless surface unavailable",VK_ERROR_EXTENSION_NOT_PRESENT);
        result=make(v->instance,&c,NULL,&v->surface);
    }else{
        if(!s.connection||!s.window)return fail(v,"native surface unavailable",VK_ERROR_INITIALIZATION_FAILED);
#ifdef _WIN32
        if(s.nativeKind!=0)return fail(v,"unsupported native surface kind",VK_ERROR_INITIALIZATION_FAILED);
        PFN_vkCreateWin32SurfaceKHR make=(PFN_vkCreateWin32SurfaceKHR)v->instanceProc(v->instance,"vkCreateWin32SurfaceKHR");
        VkWin32SurfaceCreateInfoKHR c={.sType=VK_STRUCTURE_TYPE_WIN32_SURFACE_CREATE_INFO_KHR,.hinstance=(HINSTANCE)s.connection,.hwnd=(HWND)s.window};
        if(!make)return fail(v,"Win32 surface unavailable",VK_ERROR_EXTENSION_NOT_PRESENT);
        result=make(v->instance,&c,NULL,&v->surface);
#else
        if(s.nativeKind==1){
            PFN_vkCreateWaylandSurfaceKHR make=(PFN_vkCreateWaylandSurfaceKHR)v->instanceProc(v->instance,"vkCreateWaylandSurfaceKHR");
            VkWaylandSurfaceCreateInfoKHR c={.sType=VK_STRUCTURE_TYPE_WAYLAND_SURFACE_CREATE_INFO_KHR,.display=(struct wl_display*)s.connection,.surface=(struct wl_surface*)s.window};
            if(!make)return fail(v,"Wayland surface unavailable",VK_ERROR_EXTENSION_NOT_PRESENT);
            result=make(v->instance,&c,NULL,&v->surface);
        }else if(s.nativeKind==0){
            PFN_vkCreateXcbSurfaceKHR make=(PFN_vkCreateXcbSurfaceKHR)v->instanceProc(v->instance,"vkCreateXcbSurfaceKHR");
            VkXcbSurfaceCreateInfoKHR c={.sType=VK_STRUCTURE_TYPE_XCB_SURFACE_CREATE_INFO_KHR,.connection=(xcb_connection_t*)s.connection,.window=(xcb_window_t)s.window};
            if(!make)return fail(v,"XCB surface unavailable",VK_ERROR_EXTENSION_NOT_PRESENT);
            result=make(v->instance,&c,NULL,&v->surface);
        }else return fail(v,"unsupported native surface kind",VK_ERROR_INITIALIZATION_FAILED);
#endif
    }
    if(result!=VK_SUCCESS)return fail(v,"create Vulkan surface",result);
    return 1;
}
static int supports_device(VoaVulkan *v,VkPhysicalDevice d,uint32_t *family){
    VkPhysicalDeviceSwapchainMaintenance1FeaturesEXT maintenance={.sType=VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_SWAPCHAIN_MAINTENANCE_1_FEATURES_EXT};
    VkPhysicalDeviceFeatures2 features={.sType=VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_FEATURES_2,.pNext=&maintenance};
    v->GetPhysicalDeviceFeatures2(d,&features);
    if(!maintenance.swapchainMaintenance1)return 0;
    uint32_t count=0;
    if(v->EnumerateDeviceExtensionProperties(d,NULL,&count,NULL)!=VK_SUCCESS||!count)return 0;
    VkExtensionProperties *extensions=calloc(count,sizeof(*extensions));
    if(!extensions)return 0;
    int swap=0,maint=0,mutable=0,list=0;
    if(v->EnumerateDeviceExtensionProperties(d,NULL,&count,extensions)==VK_SUCCESS)
        for(uint32_t i=0;i<count;i++){
            swap|=!strcmp(extensions[i].extensionName,VK_KHR_SWAPCHAIN_EXTENSION_NAME);
            maint|=!strcmp(extensions[i].extensionName,VK_EXT_SWAPCHAIN_MAINTENANCE_1_EXTENSION_NAME);
            mutable|=!strcmp(extensions[i].extensionName,VK_KHR_SWAPCHAIN_MUTABLE_FORMAT_EXTENSION_NAME);
            list|=!strcmp(extensions[i].extensionName,VK_KHR_IMAGE_FORMAT_LIST_EXTENSION_NAME);
        }
    free(extensions);
    if(!swap||!maint||!mutable||!list)return 0;
    v->GetPhysicalDeviceQueueFamilyProperties(d,&count,NULL);
    VkQueueFamilyProperties *queues=calloc(count,sizeof(*queues));
    if(!queues)return 0;
    v->GetPhysicalDeviceQueueFamilyProperties(d,&count,queues);
    int found=0;
    for(uint32_t i=0;i<count;i++){
        VkBool32 present=0;
        if(queues[i].queueCount&&(queues[i].queueFlags&VK_QUEUE_GRAPHICS_BIT)&&
            v->GetPhysicalDeviceSurfaceSupportKHR(d,i,v->surface,&present)==VK_SUCCESS&&present){*family=i;found=1;break;}
    }
    free(queues);
    return found;
}
enum { ATLAS_SIZE=1024, ATLAS_BYTES=ATLAS_SIZE*ATLAS_SIZE };
static int create_atlas(VoaVulkan *v){
    VkDescriptorSetLayoutBinding binding={.binding=0,.descriptorType=VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER,.descriptorCount=1,.stageFlags=VK_SHADER_STAGE_FRAGMENT_BIT};
    VkDescriptorSetLayoutCreateInfo layout={.sType=VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO,.bindingCount=1,.pBindings=&binding};
    CHECK(v,CreateDescriptorSetLayout(v->device,&layout,NULL,&v->descriptors));
    VkDescriptorPoolSize size={VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER,FRAME_COUNT};
    VkDescriptorPoolCreateInfo pool={.sType=VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO,.maxSets=FRAME_COUNT,.poolSizeCount=1,.pPoolSizes=&size};
    CHECK(v,CreateDescriptorPool(v->device,&pool,NULL,&v->descriptorPool));
    VkSamplerCreateInfo sampler={.sType=VK_STRUCTURE_TYPE_SAMPLER_CREATE_INFO,.magFilter=VK_FILTER_NEAREST,.minFilter=VK_FILTER_NEAREST,
        .mipmapMode=VK_SAMPLER_MIPMAP_MODE_NEAREST,.addressModeU=VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE,.addressModeV=VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE,
        .addressModeW=VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE,.maxLod=0};
    CHECK(v,CreateSampler(v->device,&sampler,NULL,&v->sampler));
    VkPhysicalDeviceMemoryProperties props;
    v->GetPhysicalDeviceMemoryProperties(v->physical,&props);
    for(unsigned n=0;n<FRAME_COUNT;n++){
        Frame *f=v->frames+n;
        VkImageCreateInfo image={.sType=VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO,.imageType=VK_IMAGE_TYPE_2D,.format=VK_FORMAT_R8_UNORM,
            .extent={ATLAS_SIZE,ATLAS_SIZE,1},.mipLevels=1,.arrayLayers=1,.samples=VK_SAMPLE_COUNT_1_BIT,.tiling=VK_IMAGE_TILING_OPTIMAL,
            .usage=VK_IMAGE_USAGE_TRANSFER_DST_BIT|VK_IMAGE_USAGE_SAMPLED_BIT,.sharingMode=VK_SHARING_MODE_EXCLUSIVE,.initialLayout=VK_IMAGE_LAYOUT_UNDEFINED};
        CHECK(v,CreateImage(v->device,&image,NULL,&f->atlas));
        VkMemoryRequirements req;v->GetImageMemoryRequirements(v->device,f->atlas,&req);
        uint32_t type=UINT32_MAX;
        for(uint32_t i=0;i<props.memoryTypeCount;i++)if((req.memoryTypeBits&(1u<<i))&&(props.memoryTypes[i].propertyFlags&VK_MEMORY_PROPERTY_DEVICE_LOCAL_BIT)){type=i;break;}
        if(type==UINT32_MAX)return fail(v,"device-local atlas memory unavailable",VK_ERROR_FEATURE_NOT_PRESENT);
        VkMemoryAllocateInfo allocation={.sType=VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO,.allocationSize=req.size,.memoryTypeIndex=type};
        CHECK(v,AllocateMemory(v->device,&allocation,NULL,&f->atlasMemory));
        CHECK(v,BindImageMemory(v->device,f->atlas,f->atlasMemory,0));
        VkImageViewCreateInfo view={.sType=VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO,.image=f->atlas,.viewType=VK_IMAGE_VIEW_TYPE_2D,.format=VK_FORMAT_R8_UNORM,
            .subresourceRange={VK_IMAGE_ASPECT_COLOR_BIT,0,1,0,1}};
        CHECK(v,CreateImageView(v->device,&view,NULL,&f->atlasView));
        VkDescriptorSetAllocateInfo allocate={.sType=VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO,.descriptorPool=v->descriptorPool,
            .descriptorSetCount=1,.pSetLayouts=&v->descriptors};
        CHECK(v,AllocateDescriptorSets(v->device,&allocate,&f->atlasSet));
        VkDescriptorImageInfo descriptor={.sampler=v->sampler,.imageView=f->atlasView,.imageLayout=VK_IMAGE_LAYOUT_SHADER_READ_ONLY_OPTIMAL};
        VkWriteDescriptorSet write={.sType=VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET,.dstSet=f->atlasSet,.dstBinding=0,.descriptorCount=1,
            .descriptorType=VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER,.pImageInfo=&descriptor};
        v->UpdateDescriptorSets(v->device,1,&write,0,NULL);
    }
    return 1;
}
static int open_device(VoaVulkan *v,int allowSoftware){
    uint32_t count=0;
    CHECK(v,EnumeratePhysicalDevices(v->instance,&count,NULL));
    VkPhysicalDevice *devices=calloc(count,sizeof(*devices));
    if(!devices)return fail(v,"allocate devices",VK_ERROR_OUT_OF_HOST_MEMORY);
    VkResult result=v->EnumeratePhysicalDevices(v->instance,&count,devices);
    int best=0;
    if(result==VK_SUCCESS)for(uint32_t i=0;i<count;i++){
        VkPhysicalDeviceProperties p;
        v->GetPhysicalDeviceProperties(devices[i],&p);
        if(p.apiVersion<VK_API_VERSION_1_1)continue;
        int score=p.deviceType==VK_PHYSICAL_DEVICE_TYPE_DISCRETE_GPU?3:p.deviceType==VK_PHYSICAL_DEVICE_TYPE_INTEGRATED_GPU?2:allowSoftware?1:0;
        uint32_t family;
        if(score>best&&supports_device(v,devices[i],&family)){
            best=score;v->physical=devices[i];v->family=family;v->stats.deviceType=p.deviceType;
            snprintf(v->stats.device,sizeof(v->stats.device),"%s",p.deviceName);
        }
    }
    free(devices);
    if(!best)return fail(v,"no qualified Vulkan device with present fences",VK_ERROR_FEATURE_NOT_PRESENT);
    const char *extensions[]={VK_KHR_SWAPCHAIN_EXTENSION_NAME,VK_EXT_SWAPCHAIN_MAINTENANCE_1_EXTENSION_NAME,VK_KHR_SWAPCHAIN_MUTABLE_FORMAT_EXTENSION_NAME,VK_KHR_IMAGE_FORMAT_LIST_EXTENSION_NAME};
    float priority=1;
    VkDeviceQueueCreateInfo queue={.sType=VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO,.queueFamilyIndex=v->family,.queueCount=1,.pQueuePriorities=&priority};
    VkPhysicalDeviceSwapchainMaintenance1FeaturesEXT maintenance={.sType=VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_SWAPCHAIN_MAINTENANCE_1_FEATURES_EXT,.swapchainMaintenance1=VK_TRUE};
    VkDeviceCreateInfo info={.sType=VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO,.pNext=&maintenance,.queueCreateInfoCount=1,.pQueueCreateInfos=&queue,
        .enabledExtensionCount=4,.ppEnabledExtensionNames=extensions};
    CHECK(v,CreateDevice(v->physical,&info,NULL,&v->device));
#define LOAD(name) v->name=(PFN_vk##name)v->GetDeviceProcAddr(v->device,"vk"#name);if(!v->name)return fail(v,"missing vk"#name,VK_ERROR_INITIALIZATION_FAILED);
    DEVICE_FUNCTIONS(LOAD)
#undef LOAD
    v->GetDeviceQueue(v->device,v->family,0,&v->queue);
    VkCommandPoolCreateInfo pool={.sType=VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO,.flags=VK_COMMAND_POOL_CREATE_RESET_COMMAND_BUFFER_BIT,.queueFamilyIndex=v->family};
    CHECK(v,CreateCommandPool(v->device,&pool,NULL,&v->pool));
    VkCommandBuffer commands[FRAME_COUNT];
    VkCommandBufferAllocateInfo allocate={.sType=VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO,.commandPool=v->pool,.level=VK_COMMAND_BUFFER_LEVEL_PRIMARY,.commandBufferCount=FRAME_COUNT};
    CHECK(v,AllocateCommandBuffers(v->device,&allocate,commands));
    VkSemaphoreCreateInfo semaphore={.sType=VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO};
    VkFenceCreateInfo fence={.sType=VK_STRUCTURE_TYPE_FENCE_CREATE_INFO};
    for(unsigned i=0;i<FRAME_COUNT;i++){
        Frame *f=v->frames+i;f->command=commands[i];
        CHECK(v,CreateSemaphore(v->device,&semaphore,NULL,&f->acquire));
        CHECK(v,CreateSemaphore(v->device,&semaphore,NULL,&f->rendered));
        CHECK(v,CreateFence(v->device,&fence,NULL,&f->acquired));
        CHECK(v,CreateFence(v->device,&fence,NULL,&f->submit));
        CHECK(v,CreateFence(v->device,&fence,NULL,&f->present));
    }
    return create_atlas(v);
}
VoaVulkan *voa_vk_open(VoaVulkanSurface s,char *error,uint32_t errorSize){
    VoaVulkan *v=calloc(1,sizeof(*v));
    if(v){
        int verify=s.nativeKind==1&&s.verifySoftware&&s.validation&&s.readback&&!s.headless;
        v->readback=(s.headless||verify)&&s.readback;v->lastSlot=-1;
        v->presentHook=(int (*)(uintptr_t,int))s.presentHook;v->presentContext=s.presentContext;
        if(open_instance(v,s)>0&&open_device(v,s.headless||verify)>0)return v;
        if(error&&errorSize)snprintf(error,errorSize,"%s",v->error);
        voa_vk_close(v);
    }else if(error&&errorSize)snprintf(error,errorSize,"allocate Vulkan owner");
    return NULL;
}
const char *voa_vk_error(VoaVulkan *v){return v->error;}
VoaVulkanStats voa_vk_stats(VoaVulkan *v){VoaVulkanStats s=v->stats;s.validationErrors=atomic_load(&v->validationErrors);return s;}
static int release_frame(VoaVulkan *v,Frame *f){
    if(f->acquiring){
        VkResult r=v->GetFenceStatus(v->device,f->acquired);
        if(r==VK_NOT_READY)return 0;
        if(r!=VK_SUCCESS)return fail(v,"acquire fence",r);
        f->acquiring=0;
    }
    if(f->submitting){
        VkResult r=v->GetFenceStatus(v->device,f->submit);
        if(r==VK_NOT_READY)return 0;
        if(r!=VK_SUCCESS)return fail(v,"submit fence",r);
        f->submitting=0;
    }
    if(f->presenting){
        VkResult r=v->GetFenceStatus(v->device,f->present);
        if(r==VK_NOT_READY)return 0;
        if(r!=VK_SUCCESS)return fail(v,"present fence",r);
        f->presenting=0;
    }
    return 1;
}
static int reserve_buffer(VoaVulkan *v,Buffer *b,VkDeviceSize size,VkBufferUsageFlags usage){
    if(b->capacity>=size)return 1;
    if(size>67108864)return fail(v,"Vulkan frame buffer size limit",VK_ERROR_OUT_OF_HOST_MEMORY);
    free_buffer(v,b);
    VkDeviceSize capacity=4096;
    while(capacity<size)capacity*=2;
    VkBufferCreateInfo info={.sType=VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO,.size=capacity,.usage=usage,.sharingMode=VK_SHARING_MODE_EXCLUSIVE};
    CHECK(v,CreateBuffer(v->device,&info,NULL,&b->buffer));
    VkMemoryRequirements requirements;
    v->GetBufferMemoryRequirements(v->device,b->buffer,&requirements);
    VkPhysicalDeviceMemoryProperties props;
    v->GetPhysicalDeviceMemoryProperties(v->physical,&props);
    uint32_t type=UINT32_MAX;
    VkMemoryPropertyFlags flags=VK_MEMORY_PROPERTY_HOST_VISIBLE_BIT|VK_MEMORY_PROPERTY_HOST_COHERENT_BIT;
    for(uint32_t i=0;i<props.memoryTypeCount;i++)
        if((requirements.memoryTypeBits&(1u<<i))&&(props.memoryTypes[i].propertyFlags&flags)==flags){type=i;break;}
    if(type==UINT32_MAX)return fail(v,"coherent host-visible memory unavailable",VK_ERROR_FEATURE_NOT_PRESENT);
    VkMemoryAllocateInfo allocation={.sType=VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO,.allocationSize=requirements.size,.memoryTypeIndex=type};
    CHECK(v,AllocateMemory(v->device,&allocation,NULL,&b->memory));
    CHECK(v,BindBufferMemory(v->device,b->buffer,b->memory,0));
    CHECK(v,MapMemory(v->device,b->memory,0,VK_WHOLE_SIZE,0,&b->mapped));
    b->capacity=capacity;return 1;
}
static int create_pipeline(VoaVulkan *v){
    VkShaderModule vertex=VK_NULL_HANDLE,fragment=VK_NULL_HANDLE;
    VkShaderModuleCreateInfo shader={.sType=VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO,.codeSize=sizeof(solid_vert),.pCode=solid_vert};
    CHECK(v,CreateShaderModule(v->device,&shader,NULL,&vertex));
    shader.codeSize=sizeof(solid_frag);shader.pCode=solid_frag;
    VkResult result=v->CreateShaderModule(v->device,&shader,NULL,&fragment);
    if(result!=VK_SUCCESS){v->DestroyShaderModule(v->device,vertex,NULL);return fail(v,"fragment shader",result);}
    VkPushConstantRange push={.stageFlags=VK_SHADER_STAGE_VERTEX_BIT,.size=9*sizeof(float)};
    VkPipelineLayoutCreateInfo layout={.sType=VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO,.setLayoutCount=1,.pSetLayouts=&v->descriptors,.pushConstantRangeCount=1,.pPushConstantRanges=&push};
    result=v->CreatePipelineLayout(v->device,&layout,NULL,&v->layout);
    if(result==VK_SUCCESS){
        VkPipelineShaderStageCreateInfo stages[]={
            {.sType=VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO,.stage=VK_SHADER_STAGE_VERTEX_BIT,.module=vertex,.pName="main"},
            {.sType=VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO,.stage=VK_SHADER_STAGE_FRAGMENT_BIT,.module=fragment,.pName="main"}};
        VkVertexInputBindingDescription binding={.binding=0,.stride=sizeof(VoaVulkanVertex),.inputRate=VK_VERTEX_INPUT_RATE_VERTEX};
        VkVertexInputAttributeDescription attrs[]={{0,0,VK_FORMAT_R32G32_SFLOAT,offsetof(VoaVulkanVertex,x)},
            {1,0,VK_FORMAT_R32G32B32A32_SFLOAT,offsetof(VoaVulkanVertex,r)},
            {2,0,VK_FORMAT_R32G32B32_SFLOAT,offsetof(VoaVulkanVertex,u)}};
        VkPipelineVertexInputStateCreateInfo input={.sType=VK_STRUCTURE_TYPE_PIPELINE_VERTEX_INPUT_STATE_CREATE_INFO,
            .vertexBindingDescriptionCount=1,.pVertexBindingDescriptions=&binding,.vertexAttributeDescriptionCount=3,.pVertexAttributeDescriptions=attrs};
        VkPipelineInputAssemblyStateCreateInfo assembly={.sType=VK_STRUCTURE_TYPE_PIPELINE_INPUT_ASSEMBLY_STATE_CREATE_INFO,.topology=VK_PRIMITIVE_TOPOLOGY_TRIANGLE_LIST};
        VkPipelineViewportStateCreateInfo viewport={.sType=VK_STRUCTURE_TYPE_PIPELINE_VIEWPORT_STATE_CREATE_INFO,.viewportCount=1,.scissorCount=1};
        VkPipelineRasterizationStateCreateInfo raster={.sType=VK_STRUCTURE_TYPE_PIPELINE_RASTERIZATION_STATE_CREATE_INFO,.polygonMode=VK_POLYGON_MODE_FILL,
            .cullMode=VK_CULL_MODE_NONE,.frontFace=VK_FRONT_FACE_COUNTER_CLOCKWISE,.lineWidth=1};
        VkPipelineMultisampleStateCreateInfo sampling={.sType=VK_STRUCTURE_TYPE_PIPELINE_MULTISAMPLE_STATE_CREATE_INFO,.rasterizationSamples=VK_SAMPLE_COUNT_1_BIT};
        VkPipelineColorBlendAttachmentState blend={.blendEnable=VK_TRUE,.srcColorBlendFactor=VK_BLEND_FACTOR_SRC_ALPHA,.dstColorBlendFactor=VK_BLEND_FACTOR_ONE_MINUS_SRC_ALPHA,
            .colorBlendOp=VK_BLEND_OP_ADD,.srcAlphaBlendFactor=VK_BLEND_FACTOR_ONE,.dstAlphaBlendFactor=VK_BLEND_FACTOR_ONE_MINUS_SRC_ALPHA,.alphaBlendOp=VK_BLEND_OP_ADD,
            .colorWriteMask=VK_COLOR_COMPONENT_R_BIT|VK_COLOR_COMPONENT_G_BIT|VK_COLOR_COMPONENT_B_BIT|VK_COLOR_COMPONENT_A_BIT};
        VkPipelineColorBlendStateCreateInfo colors={.sType=VK_STRUCTURE_TYPE_PIPELINE_COLOR_BLEND_STATE_CREATE_INFO,.attachmentCount=1,.pAttachments=&blend};
        VkDynamicState dynamicStates[]={VK_DYNAMIC_STATE_VIEWPORT,VK_DYNAMIC_STATE_SCISSOR};
        VkPipelineDynamicStateCreateInfo dynamic={.sType=VK_STRUCTURE_TYPE_PIPELINE_DYNAMIC_STATE_CREATE_INFO,.dynamicStateCount=2,.pDynamicStates=dynamicStates};
        VkGraphicsPipelineCreateInfo pipeline={.sType=VK_STRUCTURE_TYPE_GRAPHICS_PIPELINE_CREATE_INFO,.stageCount=2,.pStages=stages,.pVertexInputState=&input,
            .pInputAssemblyState=&assembly,.pViewportState=&viewport,.pRasterizationState=&raster,.pMultisampleState=&sampling,.pColorBlendState=&colors,
            .pDynamicState=&dynamic,.layout=v->layout,.renderPass=v->pass};
        result=v->CreateGraphicsPipelines(v->device,VK_NULL_HANDLE,1,&pipeline,NULL,&v->pipeline);
    }
    v->DestroyShaderModule(v->device,fragment,NULL);v->DestroyShaderModule(v->device,vertex,NULL);
    if(result!=VK_SUCCESS)return fail(v,"solid pipeline",result);
    return 1;
}
// Build a bounded set of tightly packed dirty copies. A slot that missed
// journal history receives a full replacement, never a stale partial atlas.
static int atlas_copies(Frame *f,uint64_t revision,uint64_t base,const VoaVulkanAtlasChange *changes,uint32_t count,
                        VkBufferImageCopy *copies,uint32_t *copyCount,VkDeviceSize *bytes){
    *bytes=0;*copyCount=0;
    if(f->atlasReady&&f->atlasRevision==revision)return 0;
    int valid=f->atlasReady&&base&&base<=f->atlasRevision&&f->atlasRevision<revision&&count&&count<=256&&changes;
    uint64_t previous=base;int known=f->atlasRevision==base;
    VkDeviceSize offset=0;
    if(valid)for(uint32_t i=0;i<count;i++){
        const VoaVulkanAtlasChange *p=changes+i;
        if(p->revision<=previous||p->revision>revision||!p->width||!p->height||p->x>=ATLAS_SIZE||p->y>=ATLAS_SIZE||
            p->width>ATLAS_SIZE-p->x||p->height>ATLAS_SIZE-p->y){valid=0;break;}
        previous=p->revision;known|=p->revision==f->atlasRevision;
        if(p->revision<=f->atlasRevision)continue;
        offset=(offset+3)&~(VkDeviceSize)3;
        VkDeviceSize size=(VkDeviceSize)p->width*p->height;
        if(offset+size>ATLAS_BYTES){valid=0;break;}
        copies[*copyCount]=(VkBufferImageCopy){.bufferOffset=offset,.imageSubresource={VK_IMAGE_ASPECT_COLOR_BIT,0,0,1},
            .imageOffset={(int32_t)p->x,(int32_t)p->y,0},.imageExtent={p->width,p->height,1}};
        (*copyCount)++;offset+=size;*bytes+=size;
    }
    // Vulkan copy regions must not race on the same destination pixels.
    // Collapse overlapping journal writes into a single final-state rectangle.
    if(valid&&*copyCount>1){
        int overlap=0;uint32_t left=ATLAS_SIZE,top=ATLAS_SIZE,right=0,bottom=0;
        for(uint32_t i=0;i<*copyCount;i++){
            VkBufferImageCopy *a=copies+i;
            uint32_t ax=(uint32_t)a->imageOffset.x,ay=(uint32_t)a->imageOffset.y,ar=ax+a->imageExtent.width,ab=ay+a->imageExtent.height;
            if(ax<left)left=ax;
            if(ay<top)top=ay;
            if(ar>right)right=ar;
            if(ab>bottom)bottom=ab;
            for(uint32_t j=0;j<i;j++){
                VkBufferImageCopy *b=copies+j;
                uint32_t bx=(uint32_t)b->imageOffset.x,by=(uint32_t)b->imageOffset.y;
                if(ax<bx+b->imageExtent.width&&bx<ar&&ay<by+b->imageExtent.height&&by<ab)overlap=1;
            }
        }
        if(overlap){
            copies[0]=(VkBufferImageCopy){.imageSubresource={VK_IMAGE_ASPECT_COLOR_BIT,0,0,1},.imageOffset={(int32_t)left,(int32_t)top,0},
                .imageExtent={right-left,bottom-top,1}};
            *copyCount=1;*bytes=(VkDeviceSize)(right-left)*(bottom-top);offset=*bytes;
        }
    }
    if(!valid||!known||previous!=revision||!*copyCount){
        copies[0]=(VkBufferImageCopy){.imageSubresource={VK_IMAGE_ASPECT_COLOR_BIT,0,0,1},.imageExtent={ATLAS_SIZE,ATLAS_SIZE,1}};
        *copyCount=1;*bytes=ATLAS_BYTES;offset=ATLAS_BYTES;
    }
    return (int)offset;
}
static uint32_t clamp(uint32_t x,uint32_t low,uint32_t high){return x<low?low:x>high?high:x;}
static int recreate_swapchain(VoaVulkan *v,uint32_t width,uint32_t height){
    for(unsigned i=0;i<FRAME_COUNT;i++){int state=release_frame(v,v->frames+i);if(state<=0)return state;}
    VkSurfaceCapabilitiesKHR caps;
    CHECK(v,GetPhysicalDeviceSurfaceCapabilitiesKHR(v->physical,v->surface,&caps));
    VkExtent2D extent=caps.currentExtent;
    if(extent.width==UINT32_MAX)extent=(VkExtent2D){clamp(width,caps.minImageExtent.width,caps.maxImageExtent.width),clamp(height,caps.minImageExtent.height,caps.maxImageExtent.height)};
    if(!extent.width||!extent.height)return 0;
    if(extent.width!=width||extent.height!=height)return 0;
    if(caps.currentTransform!=VK_SURFACE_TRANSFORM_IDENTITY_BIT_KHR)return fail(v,"surface transform requires adapter support",VK_ERROR_FORMAT_NOT_SUPPORTED);
    if(!(caps.supportedUsageFlags&VK_IMAGE_USAGE_COLOR_ATTACHMENT_BIT))
        return fail(v,"surface missing render usage",VK_ERROR_FORMAT_NOT_SUPPORTED);
    uint32_t count=0;
    CHECK(v,GetPhysicalDeviceSurfaceFormatsKHR(v->physical,v->surface,&count,NULL));
    VkSurfaceFormatKHR *formats=calloc(count,sizeof(*formats));
    if(!formats)return fail(v,"allocate surface formats",VK_ERROR_OUT_OF_HOST_MEMORY);
    VkResult r=v->GetPhysicalDeviceSurfaceFormatsKHR(v->physical,v->surface,&count,formats);
    VkFormat format=VK_FORMAT_UNDEFINED,viewFormat=VK_FORMAT_UNDEFINED;
    if(r==VK_SUCCESS)for(uint32_t i=0;i<count;i++){
        if(formats[i].colorSpace!=VK_COLOR_SPACE_SRGB_NONLINEAR_KHR)continue;
        if(formats[i].format==VK_FORMAT_B8G8R8A8_SRGB||formats[i].format==VK_FORMAT_R8G8B8A8_SRGB){format=viewFormat=formats[i].format;break;}
        if(format==VK_FORMAT_UNDEFINED&&(formats[i].format==VK_FORMAT_B8G8R8A8_UNORM||formats[i].format==VK_FORMAT_R8G8B8A8_UNORM)){
            format=formats[i].format;
            viewFormat=format==VK_FORMAT_B8G8R8A8_UNORM?VK_FORMAT_B8G8R8A8_SRGB:VK_FORMAT_R8G8B8A8_SRGB;
        }
    }
    free(formats);
    if(format==VK_FORMAT_UNDEFINED)return fail(v,"sRGB swapchain unavailable",VK_ERROR_FORMAT_NOT_SUPPORTED);
    VkCompositeAlphaFlagBitsKHR alpha=VK_COMPOSITE_ALPHA_OPAQUE_BIT_KHR;
    if(!(caps.supportedCompositeAlpha&alpha))return fail(v,"opaque surface unavailable",VK_ERROR_FORMAT_NOT_SUPPORTED);
    VkFormat viewFormats[]={format,viewFormat};
    VkImageFormatListCreateInfo list={.sType=VK_STRUCTURE_TYPE_IMAGE_FORMAT_LIST_CREATE_INFO,.viewFormatCount=2,.pViewFormats=viewFormats};
    v->captureSupported=(caps.supportedUsageFlags&VK_IMAGE_USAGE_TRANSFER_SRC_BIT)!=0;
    if(v->readback&&!v->captureSupported)
        return fail(v,"surface lacks test readback",VK_ERROR_FORMAT_NOT_SUPPORTED);
    VkSwapchainCreateInfoKHR info={.sType=VK_STRUCTURE_TYPE_SWAPCHAIN_CREATE_INFO_KHR,
        .flags=format==viewFormat?0:VK_SWAPCHAIN_CREATE_MUTABLE_FORMAT_BIT_KHR,.pNext=format==viewFormat?NULL:&list,.surface=v->surface,.minImageCount=caps.minImageCount,
        .imageFormat=format,.imageColorSpace=VK_COLOR_SPACE_SRGB_NONLINEAR_KHR,.imageExtent=extent,.imageArrayLayers=1,
        .imageUsage=VK_IMAGE_USAGE_COLOR_ATTACHMENT_BIT|(v->captureSupported?VK_IMAGE_USAGE_TRANSFER_SRC_BIT:0),.imageSharingMode=VK_SHARING_MODE_EXCLUSIVE,
        .preTransform=caps.currentTransform,.compositeAlpha=alpha,.presentMode=VK_PRESENT_MODE_FIFO_KHR,.clipped=VK_TRUE,.oldSwapchain=v->swapchain};
    VkSwapchainKHR next=VK_NULL_HANDLE;
    r=v->CreateSwapchainKHR(v->device,&info,NULL,&next);
    // oldSwapchain is retired even when creation fails.
    destroy_swapchain(v);
    if(r==VK_ERROR_OUT_OF_DATE_KHR)return 0;
    if(r!=VK_SUCCESS)return fail(v,"create swapchain",r);
    v->swapchain=next;
    CHECK(v,GetSwapchainImagesKHR(v->device,next,&count,NULL));
    v->images=calloc(count,sizeof(*v->images));
    if(!v->images)return fail(v,"allocate swapchain images",VK_ERROR_OUT_OF_HOST_MEMORY);
    CHECK(v,GetSwapchainImagesKHR(v->device,next,&count,v->images));
    v->imageCount=count;
    v->views=calloc(count,sizeof(*v->views));v->framebuffers=calloc(count,sizeof(*v->framebuffers));
    if(!v->views||!v->framebuffers)return fail(v,"allocate render targets",VK_ERROR_OUT_OF_HOST_MEMORY);
    VkAttachmentDescription attachment={.format=viewFormat,.samples=VK_SAMPLE_COUNT_1_BIT,.loadOp=VK_ATTACHMENT_LOAD_OP_CLEAR,
        .storeOp=VK_ATTACHMENT_STORE_OP_STORE,.stencilLoadOp=VK_ATTACHMENT_LOAD_OP_DONT_CARE,.stencilStoreOp=VK_ATTACHMENT_STORE_OP_DONT_CARE,
        .initialLayout=VK_IMAGE_LAYOUT_UNDEFINED,.finalLayout=VK_IMAGE_LAYOUT_PRESENT_SRC_KHR};
    VkAttachmentReference color={.attachment=0,.layout=VK_IMAGE_LAYOUT_COLOR_ATTACHMENT_OPTIMAL};
    VkSubpassDescription subpass={.pipelineBindPoint=VK_PIPELINE_BIND_POINT_GRAPHICS,.colorAttachmentCount=1,.pColorAttachments=&color};
    VkSubpassDependency dependencies[]={
        {.srcSubpass=VK_SUBPASS_EXTERNAL,.dstSubpass=0,.srcStageMask=VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT,
            .dstStageMask=VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT,.dstAccessMask=VK_ACCESS_COLOR_ATTACHMENT_WRITE_BIT},
        {.srcSubpass=0,.dstSubpass=VK_SUBPASS_EXTERNAL,.srcStageMask=VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT,
            .dstStageMask=VK_PIPELINE_STAGE_TRANSFER_BIT,.srcAccessMask=VK_ACCESS_COLOR_ATTACHMENT_WRITE_BIT,.dstAccessMask=VK_ACCESS_TRANSFER_READ_BIT}};

    VkRenderPassCreateInfo pass={.sType=VK_STRUCTURE_TYPE_RENDER_PASS_CREATE_INFO,.attachmentCount=1,.pAttachments=&attachment,
        .subpassCount=1,.pSubpasses=&subpass,.dependencyCount=2,.pDependencies=dependencies};
    CHECK(v,CreateRenderPass(v->device,&pass,NULL,&v->pass));
    if(v->captureSupported){
        attachment.finalLayout=VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL;
        CHECK(v,CreateRenderPass(v->device,&pass,NULL,&v->capturePass));
    }
    for(uint32_t i=0;i<count;i++){
        VkImageViewCreateInfo view={.sType=VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO,.image=v->images[i],.viewType=VK_IMAGE_VIEW_TYPE_2D,
            .format=viewFormat,.subresourceRange={VK_IMAGE_ASPECT_COLOR_BIT,0,1,0,1}};
        CHECK(v,CreateImageView(v->device,&view,NULL,&v->views[i]));
        VkFramebufferCreateInfo frame={.sType=VK_STRUCTURE_TYPE_FRAMEBUFFER_CREATE_INFO,.renderPass=v->pass,.attachmentCount=1,
            .pAttachments=&v->views[i],.width=extent.width,.height=extent.height,.layers=1};
        CHECK(v,CreateFramebuffer(v->device,&frame,NULL,&v->framebuffers[i]));
    }
    if(create_pipeline(v)<0)return VOA_VK_FAILED;
    v->lastSlot=-1;v->extent=extent;v->requested=(VkExtent2D){width,height};v->format=format;v->recreate=0;
    v->stats.width=extent.width;v->stats.height=extent.height;v->stats.format=format;v->stats.viewFormat=viewFormat;v->stats.generations++;
    return 1;
}
int voa_vk_draw(VoaVulkan *v,uint32_t width,uint32_t height,float r,float g,float b,
    const VoaVulkanVertex *vertices,uint32_t vertexCount,uint64_t geometryRevision,const VoaVulkanVertex *dynamic,uint32_t dynamicCount,const VoaVulkanBatch *batches,uint32_t batchCount,const uint8_t *atlas,uint64_t atlasRevision,uint64_t atlasBase,const VoaVulkanAtlasChange *changes,uint32_t changeCount,int capture){
    if(v->failed)return VOA_VK_FAILED;
    if(!width||!height)return VOA_VK_DEFERRED;
    if((vertexCount&&!vertices)||(batchCount&&!batches)||(dynamicCount&&!dynamic)||(uint64_t)vertexCount+dynamicCount>67108864/sizeof(*vertices)||batchCount>1000000)
        return fail(v,"invalid geometry count",VK_ERROR_INITIALIZATION_FAILED);
    for(uint32_t i=0;i<batchCount;i++){
        uint32_t count=batches[i].dynamic?dynamicCount:vertexCount;
        if(batches[i].dynamic>1||batches[i].first>count||batches[i].count>count-batches[i].first||batches[i].count%3)
            return fail(v,"invalid draw range",VK_ERROR_INITIALIZATION_FAILED);
    }
    if(!v->swapchain||v->recreate||v->requested.width!=width||v->requested.height!=height){
        int result=recreate_swapchain(v,width,height);if(result<=0)return result;
    }
    capture=capture||v->readback;
    if(capture&&!v->captureSupported)return fail(v,"surface lacks capture support",VK_ERROR_FORMAT_NOT_SUPPORTED);
    Frame *f=v->frames+v->slot;
    int ready=release_frame(v,f);if(ready<=0)return ready;
    uint32_t index;
    CHECK(v,ResetFences(v->device,1,&f->acquired));
    VkResult result=v->AcquireNextImageKHR(v->device,v->swapchain,0,f->acquire,f->acquired,&index);
    if(result==VK_NOT_READY||result==VK_TIMEOUT)return VOA_VK_DEFERRED;
    if(result==VK_ERROR_OUT_OF_DATE_KHR){v->recreate=1;return VOA_VK_DEFERRED;}
    if(result!=VK_SUCCESS&&result!=VK_SUBOPTIMAL_KHR)return fail(v,"acquire image",result);
    f->acquiring=1;
    if(result==VK_SUBOPTIMAL_KHR)v->recreate=1;
    VkBufferImageCopy copies[256];uint32_t copyCount;VkDeviceSize atlasBytes;
    int upload=atlas_copies(f,atlasRevision,atlasBase,changes,changeCount,copies,&copyCount,&atlasBytes);
    if(upload){
        if(reserve_buffer(v,&f->staging,(VkDeviceSize)upload,VK_BUFFER_USAGE_TRANSFER_SRC_BIT)<0)return VOA_VK_FAILED;
        for(uint32_t i=0;i<copyCount;i++){
            VkBufferImageCopy *p=copies+i;
            for(uint32_t row=0;row<p->imageExtent.height;row++){
                uint8_t *dst=(uint8_t*)f->staging.mapped+p->bufferOffset+(size_t)row*p->imageExtent.width;
                if(atlas)memcpy(dst,atlas+(p->imageOffset.y+row)*ATLAS_SIZE+p->imageOffset.x,p->imageExtent.width);
                else memset(dst,0,p->imageExtent.width);
            }
        }
    }
    int geometryUpload=vertexCount&&(!geometryRevision||f->geometryRevision!=geometryRevision||f->geometryCount!=vertexCount);
    if(geometryUpload){
        VkDeviceSize size=(VkDeviceSize)vertexCount*sizeof(*vertices);
        if(reserve_buffer(v,&f->vertices,size,VK_BUFFER_USAGE_VERTEX_BUFFER_BIT)<0)return VOA_VK_FAILED;
        memcpy(f->vertices.mapped,vertices,(size_t)size);
    }
    if(dynamicCount){
        VkDeviceSize size=(VkDeviceSize)dynamicCount*sizeof(*dynamic);
        if(reserve_buffer(v,&f->dynamic,size,VK_BUFFER_USAGE_VERTEX_BUFFER_BIT)<0)return VOA_VK_FAILED;
        memcpy(f->dynamic.mapped,dynamic,(size_t)size);
    }
    if(capture){
        VkDeviceSize size=(VkDeviceSize)v->extent.width*v->extent.height*4;
        if(reserve_buffer(v,&f->readback,size,VK_BUFFER_USAGE_TRANSFER_DST_BIT)<0)return VOA_VK_FAILED;
        f->readSize=(uint32_t)size;
    }else f->readSize=0;
    CHECK(v,ResetCommandBuffer(f->command,0));
    VkCommandBufferBeginInfo begin={.sType=VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO,.flags=VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT};
    CHECK(v,BeginCommandBuffer(f->command,&begin));
    if(upload){
        VkImageMemoryBarrier image={.sType=VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER,
            .srcAccessMask=f->atlasReady?VK_ACCESS_SHADER_READ_BIT:0,.dstAccessMask=VK_ACCESS_TRANSFER_WRITE_BIT,
            .oldLayout=f->atlasReady?VK_IMAGE_LAYOUT_SHADER_READ_ONLY_OPTIMAL:VK_IMAGE_LAYOUT_UNDEFINED,.newLayout=VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL,
            .srcQueueFamilyIndex=VK_QUEUE_FAMILY_IGNORED,.dstQueueFamilyIndex=VK_QUEUE_FAMILY_IGNORED,.image=f->atlas,
            .subresourceRange={VK_IMAGE_ASPECT_COLOR_BIT,0,1,0,1}};
        v->CmdPipelineBarrier(f->command,f->atlasReady?VK_PIPELINE_STAGE_FRAGMENT_SHADER_BIT:VK_PIPELINE_STAGE_TOP_OF_PIPE_BIT,
            VK_PIPELINE_STAGE_TRANSFER_BIT,0,0,NULL,0,NULL,1,&image);
        v->CmdCopyBufferToImage(f->command,f->staging.buffer,f->atlas,VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL,copyCount,copies);
        image.srcAccessMask=VK_ACCESS_TRANSFER_WRITE_BIT;image.dstAccessMask=VK_ACCESS_SHADER_READ_BIT;
        image.oldLayout=VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL;image.newLayout=VK_IMAGE_LAYOUT_SHADER_READ_ONLY_OPTIMAL;
        v->CmdPipelineBarrier(f->command,VK_PIPELINE_STAGE_TRANSFER_BIT,VK_PIPELINE_STAGE_FRAGMENT_SHADER_BIT,0,0,NULL,0,NULL,1,&image);
    }
    VkClearValue color={.color={{r,g,b,1}}};
    VkRenderPassBeginInfo pass={.sType=VK_STRUCTURE_TYPE_RENDER_PASS_BEGIN_INFO,.renderPass=capture?v->capturePass:v->pass,.framebuffer=v->framebuffers[index],
        .renderArea={{0,0},v->extent},.clearValueCount=1,.pClearValues=&color};
    v->CmdBeginRenderPass(f->command,&pass,VK_SUBPASS_CONTENTS_INLINE);
    if(vertexCount||dynamicCount){
        VkViewport viewport={0,0,(float)v->extent.width,(float)v->extent.height,0,1};
        VkDeviceSize offset=0;
        v->CmdBindPipeline(f->command,VK_PIPELINE_BIND_POINT_GRAPHICS,v->pipeline);
        v->CmdBindDescriptorSets(f->command,VK_PIPELINE_BIND_POINT_GRAPHICS,v->layout,0,1,&f->atlasSet,0,NULL);
        v->CmdSetViewport(f->command,0,1,&viewport);
        uint32_t bound=2;
        for(uint32_t i=0;i<batchCount;i++){
            const VoaVulkanBatch *draw=batches+i;
            uint32_t x=clamp(draw->x,0,v->extent.width),y=clamp(draw->y,0,v->extent.height);
            VkRect2D clip={{(int32_t)x,(int32_t)y},{clamp(draw->width,0,v->extent.width-x),clamp(draw->height,0,v->extent.height-y)}};
            if(!clip.extent.width||!clip.extent.height||!draw->count)continue;
            if(bound!=draw->dynamic){
                VkBuffer buffer=draw->dynamic?f->dynamic.buffer:f->vertices.buffer;
                v->CmdBindVertexBuffers(f->command,0,1,&buffer,&offset);bound=draw->dynamic;
            }
            float pose[]={2.f/v->extent.width,2.f/v->extent.height,draw->cx,draw->cy,draw->cs,draw->sn,draw->dx,draw->dy,draw->opacity};
            v->CmdPushConstants(f->command,v->layout,VK_SHADER_STAGE_VERTEX_BIT,0,sizeof(pose),pose);
            v->CmdSetScissor(f->command,0,1,&clip);v->CmdDraw(f->command,draw->count,1,draw->first,0);
        }
    }
    v->CmdEndRenderPass(f->command);
    if(capture){
        VkBufferImageCopy copy={.imageSubresource={VK_IMAGE_ASPECT_COLOR_BIT,0,0,1},.imageExtent={v->extent.width,v->extent.height,1}};
        v->CmdCopyImageToBuffer(f->command,v->images[index],VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL,f->readback.buffer,1,&copy);
        VkImageMemoryBarrier image={.sType=VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER,.srcAccessMask=VK_ACCESS_TRANSFER_READ_BIT,
            .oldLayout=VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL,.newLayout=VK_IMAGE_LAYOUT_PRESENT_SRC_KHR,
            .srcQueueFamilyIndex=VK_QUEUE_FAMILY_IGNORED,.dstQueueFamilyIndex=VK_QUEUE_FAMILY_IGNORED,.image=v->images[index],
            .subresourceRange={VK_IMAGE_ASPECT_COLOR_BIT,0,1,0,1}};
        VkBufferMemoryBarrier buffer={.sType=VK_STRUCTURE_TYPE_BUFFER_MEMORY_BARRIER,.srcAccessMask=VK_ACCESS_TRANSFER_WRITE_BIT,.dstAccessMask=VK_ACCESS_HOST_READ_BIT,
            .srcQueueFamilyIndex=VK_QUEUE_FAMILY_IGNORED,.dstQueueFamilyIndex=VK_QUEUE_FAMILY_IGNORED,.buffer=f->readback.buffer,.size=VK_WHOLE_SIZE};
        v->CmdPipelineBarrier(f->command,VK_PIPELINE_STAGE_TRANSFER_BIT,VK_PIPELINE_STAGE_HOST_BIT|VK_PIPELINE_STAGE_BOTTOM_OF_PIPE_BIT,0,0,NULL,1,&buffer,1,&image);
    }
    CHECK(v,EndCommandBuffer(f->command));
    VkPipelineStageFlags stage=VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT;
    VkSubmitInfo submit={.sType=VK_STRUCTURE_TYPE_SUBMIT_INFO,.waitSemaphoreCount=1,.pWaitSemaphores=&f->acquire,.pWaitDstStageMask=&stage,
        .commandBufferCount=1,.pCommandBuffers=&f->command,.signalSemaphoreCount=1,.pSignalSemaphores=&f->rendered};
    CHECK(v,ResetFences(v->device,1,&f->submit));
    CHECK(v,QueueSubmit(v->queue,1,&submit,f->submit));
    f->submitting=1;v->stats.submitted++;v->lastSlot=(int)v->slot;
    if(upload){f->atlasReady=1;f->atlasRevision=atlasRevision;v->stats.atlasUploads++;v->stats.atlasBytes+=atlasBytes;}
        if(geometryUpload){v->stats.geometryBytes+=(uint64_t)vertexCount*sizeof(*vertices);}
    f->geometryRevision=geometryRevision;f->geometryCount=vertexCount;
    v->stats.dynamicBytes+=(uint64_t)dynamicCount*sizeof(*dynamic);
    v->stats.stagingBytes+=atlasBytes+(geometryUpload?(uint64_t)vertexCount*sizeof(*vertices):0)+(uint64_t)dynamicCount*sizeof(*dynamic);
    CHECK(v,ResetFences(v->device,1,&f->present));
    VkSwapchainPresentFenceInfoEXT fence={.sType=VK_STRUCTURE_TYPE_SWAPCHAIN_PRESENT_FENCE_INFO_EXT,.swapchainCount=1,.pFences=&f->present};
    VkPresentInfoKHR present={.sType=VK_STRUCTURE_TYPE_PRESENT_INFO_KHR,.pNext=&fence,.waitSemaphoreCount=1,.pWaitSemaphores=&f->rendered,
        .swapchainCount=1,.pSwapchains=&v->swapchain,.pImageIndices=&index};
    // Once a swapchain image is acquired and submitted, stage native child
    // geometry at the last possible owner-thread boundary. A failed acquire
    // never calls this hook and never hands decoration buffers to compositors.
    int nativeReady=!v->presentHook||v->presentHook(v->presentContext,0);
    result=v->QueuePresentKHR(v->queue,&present);
    if(v->presentHook)v->presentHook(v->presentContext,nativeReady&&(result==VK_SUCCESS||result==VK_SUBOPTIMAL_KHR)?1:-1);
    if(result==VK_SUCCESS||result==VK_SUBOPTIMAL_KHR||result==VK_ERROR_OUT_OF_DATE_KHR||result==VK_ERROR_SURFACE_LOST_KHR)f->presenting=1;
    v->slot=(v->slot+1)%FRAME_COUNT;
    if(!nativeReady)return fail(v,"native presentation hook",VK_ERROR_SURFACE_LOST_KHR);
    if(result==VK_ERROR_OUT_OF_DATE_KHR){v->recreate=1;return VOA_VK_DEFERRED;}
    if(result==VK_SUBOPTIMAL_KHR)v->recreate=1;
    else if(result!=VK_SUCCESS)return fail(v,"present",result);
    v->stats.presented++;
    return VOA_VK_PRESENTED;
}

int voa_vk_read(VoaVulkan *v,uint8_t *bytes,uint32_t size){
    if(v->lastSlot<0||!bytes)return VOA_VK_FAILED;
    Frame *f=v->frames+v->lastSlot;
    if(size!=f->readSize)return VOA_VK_FAILED;
    if(f->submitting){
        VkResult r=v->GetFenceStatus(v->device,f->submit);
        if(r==VK_NOT_READY)return VOA_VK_DEFERRED;
        if(r!=VK_SUCCESS)return fail(v,"readback fence",r);
    }
    memcpy(bytes,f->readback.mapped,size);return VOA_VK_PRESENTED;
}
