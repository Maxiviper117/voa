#include "native.h"

// SDL owns the target texture and atlas. Only borrow their GPU handles.
typedef struct {
    SDL_GPUDevice *device;
    SDL_GPUGraphicsPipeline *pipeline;
    SDL_GPUSampler *sampler;
    SDL_Texture *target;
    SDL_GPUBuffer *vertices;
} MotionGPU;

static SDL_GPUTexture *motion_texture(SDL_Texture *tex) {
    return SDL_GetPointerProperty(SDL_GetTextureProperties(tex), SDL_PROP_TEXTURE_GPU_TEXTURE_POINTER, NULL);
}

static void motion_close(MotionGPU *m) {
    if (!m) return;
    if (m->vertices) SDL_ReleaseGPUBuffer(m->device, m->vertices);
    if (m->pipeline) SDL_ReleaseGPUGraphicsPipeline(m->device, m->pipeline);
    if (m->sampler) SDL_ReleaseGPUSampler(m->device, m->sampler);
    if (m->target) SDL_DestroyTexture(m->target);
    SDL_free(m);
}

static MotionGPU *motion_open(SDL_Renderer *r, int w, int h, SDL_GPUShaderFormat format,
                              const Uint8 *vs, size_t vn, const Uint8 *fs, size_t fn) {
    SDL_GPUDevice *d = SDL_GetGPURendererDevice(r);
    MotionGPU *m = SDL_calloc(1, sizeof(*m));
    if (!m) return NULL;
    m->device = d;
    m->target = SDL_CreateTexture(r, SDL_PIXELFORMAT_RGBA32, SDL_TEXTUREACCESS_TARGET, w, h);
    if (!m->target || !motion_texture(m->target) || !SDL_SetTextureBlendMode(m->target, SDL_BLENDMODE_NONE)) goto fail;
    SDL_GPUSamplerCreateInfo sampler = {
        .address_mode_u = SDL_GPU_SAMPLERADDRESSMODE_CLAMP_TO_EDGE,
        .address_mode_v = SDL_GPU_SAMPLERADDRESSMODE_CLAMP_TO_EDGE
    };
    m->sampler = SDL_CreateGPUSampler(d, &sampler);
    if (!m->sampler) goto fail;
    SDL_GPUShaderCreateInfo vertex = {
        .code = vs, .code_size = vn, .entrypoint = "vertex", .format = format,
        .stage = SDL_GPU_SHADERSTAGE_VERTEX, .num_uniform_buffers = 1
    };
    SDL_GPUShaderCreateInfo fragment = {
        .code = fs, .code_size = fn, .entrypoint = "fragment", .format = format,
        .stage = SDL_GPU_SHADERSTAGE_FRAGMENT, .num_samplers = 1
    };
    SDL_GPUShader *v = SDL_CreateGPUShader(d, &vertex);
    if (!v) goto fail;
    SDL_GPUShader *f = SDL_CreateGPUShader(d, &fragment);
    if (!f) {
        SDL_ReleaseGPUShader(d, v);
        goto fail;
    }
    SDL_GPUVertexBufferDescription buffer = {.pitch = sizeof(GPUVertex)};
    SDL_GPUVertexAttribute attributes[] = {
        {0, 0, SDL_GPU_VERTEXELEMENTFORMAT_FLOAT2, offsetof(GPUVertex, position)},
        {1, 0, SDL_GPU_VERTEXELEMENTFORMAT_FLOAT4, offsetof(GPUVertex, color)},
        {2, 0, SDL_GPU_VERTEXELEMENTFORMAT_FLOAT2, offsetof(GPUVertex, tex_coord)}
    };
    SDL_GPUColorTargetDescription target = {
        .format = SDL_GPU_TEXTUREFORMAT_R8G8B8A8_UNORM,
        .blend_state = {
            .enable_blend = true,
            .src_color_blendfactor = SDL_GPU_BLENDFACTOR_SRC_ALPHA,
            .dst_color_blendfactor = SDL_GPU_BLENDFACTOR_ONE_MINUS_SRC_ALPHA,
            .color_blend_op = SDL_GPU_BLENDOP_ADD,
            .src_alpha_blendfactor = SDL_GPU_BLENDFACTOR_ONE,
            .dst_alpha_blendfactor = SDL_GPU_BLENDFACTOR_ONE_MINUS_SRC_ALPHA,
            .alpha_blend_op = SDL_GPU_BLENDOP_ADD
        }
    };
    SDL_GPUGraphicsPipelineCreateInfo info = {
        .vertex_shader = v, .fragment_shader = f,
        .vertex_input_state = {&buffer, 1, attributes, 3},
        .primitive_type = SDL_GPU_PRIMITIVETYPE_TRIANGLELIST,
        .target_info = {.color_target_descriptions = &target, .num_color_targets = 1}
    };
    m->pipeline = SDL_CreateGPUGraphicsPipeline(d, &info);
    SDL_ReleaseGPUShader(d, v);
    SDL_ReleaseGPUShader(d, f);
    if (m->pipeline) return m;
fail:
    motion_close(m);
    return NULL;
}

static bool motion_resize(SDL_Renderer *r, MotionGPU *m,int w,int h){
    SDL_Texture *next=SDL_CreateTexture(r,SDL_PIXELFORMAT_RGBA32,SDL_TEXTUREACCESS_TARGET,w,h);
    if(!next)return false;
    if(!motion_texture(next) || !SDL_SetTextureBlendMode(next,SDL_BLENDMODE_NONE)){
        SDL_DestroyTexture(next);return false;
    }
    SDL_DestroyTexture(m->target);m->target=next;
    return true;
}

// SDL batches atlas uploads until submission. A one-pixel read on the target
// synchronizes those writes before the independent motion command buffer.
static bool motion_sync(SDL_Renderer *r, MotionGPU *m) {
    SDL_Rect pixel = {0, 0, 1, 1};
    if (!SDL_SetRenderTarget(r, m->target)) return false;
    SDL_Surface *s = SDL_RenderReadPixels(r, &pixel);
    bool ok = SDL_SetRenderTarget(r, NULL) && s != NULL;
    if (s) SDL_DestroySurface(s);
    return ok;
}

static bool motion_upload(MotionGPU *m, GPUVertex *vertices, Uint32 bytes) {
    SDL_GPUDevice *d = m->device;
    SDL_GPUTransferBufferCreateInfo ti = {.usage = SDL_GPU_TRANSFERBUFFERUSAGE_UPLOAD, .size = bytes};
    SDL_GPUTransferBuffer *stage = SDL_CreateGPUTransferBuffer(d, &ti);
    if (!stage) return false;
    void *mapped = SDL_MapGPUTransferBuffer(d, stage, false);
    if (!mapped) goto fail;
    SDL_memcpy(mapped, vertices, bytes);
    SDL_UnmapGPUTransferBuffer(d, stage);
    SDL_GPUBufferCreateInfo bi = {.usage = SDL_GPU_BUFFERUSAGE_VERTEX, .size = bytes};
    SDL_GPUBuffer *next = SDL_CreateGPUBuffer(d, &bi);
    if (!next) goto fail;
    SDL_GPUCommandBuffer *cmd = SDL_AcquireGPUCommandBuffer(d);
    if (!cmd) {
        SDL_ReleaseGPUBuffer(d, next);
        goto fail;
    }
    SDL_GPUCopyPass *copy = SDL_BeginGPUCopyPass(cmd);
    SDL_GPUTransferBufferLocation src = {.transfer_buffer = stage};
    SDL_GPUBufferRegion dst = {.buffer = next, .size = bytes};
    SDL_UploadToGPUBuffer(copy, &src, &dst, false);
    SDL_EndGPUCopyPass(copy);
    if (!SDL_SubmitGPUCommandBuffer(cmd)) {
        SDL_ReleaseGPUBuffer(d, next);
        goto fail;
    }
    SDL_ReleaseGPUTransferBuffer(d, stage);
    if (m->vertices) SDL_ReleaseGPUBuffer(d, m->vertices);
    m->vertices = next;
    return true;
fail:
    SDL_ReleaseGPUTransferBuffer(d, stage);
    return false;
}

typedef struct {
    float pose[12];
    Uint32 first, count;
} MotionDraw;

static bool motion_draw(MotionGPU *m, SDL_Renderer *r, SDL_Texture *atlas, MotionDraw *draws, int n) {
    SDL_GPUTextureSamplerBinding binding = {motion_texture(atlas), m->sampler};
    if (!binding.texture) return SDL_SetError("GPU atlas unavailable");
    SDL_GPUCommandBuffer *cmd = SDL_AcquireGPUCommandBuffer(m->device);
    if (!cmd) return false;
    SDL_GPUColorTargetInfo target = {
        .texture = motion_texture(m->target),
        .load_op = SDL_GPU_LOADOP_CLEAR, .store_op = SDL_GPU_STOREOP_STORE
    };
    SDL_GPURenderPass *pass = SDL_BeginGPURenderPass(cmd, &target, 1, NULL);
    if (n) {
        SDL_GPUBufferBinding vb = {m->vertices, 0};
        SDL_BindGPUGraphicsPipeline(pass, m->pipeline);
        SDL_BindGPUVertexBuffers(pass, 0, &vb, 1);
        SDL_BindGPUFragmentSamplers(pass, 0, &binding, 1);
        for (int i = 0; i < n; i++) {
            SDL_PushGPUVertexUniformData(cmd, 0, draws[i].pose, sizeof(draws[i].pose));
            SDL_DrawGPUPrimitives(pass, draws[i].count, 1, draws[i].first, 0);
        }
    }
    SDL_EndGPURenderPass(pass);
    return SDL_SubmitGPUCommandBuffer(cmd) && SDL_RenderTexture(r, m->target, NULL, NULL);
}
